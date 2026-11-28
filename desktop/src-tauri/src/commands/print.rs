//! Direct printing to a printer installed on the desktop machine.
//!
//! A WebView cannot talk to the Windows print spooler (or CUPS) directly, so
//! this module writes the already-rendered PDF to a temporary file and asks
//! the operating system to print it. The server bakes copy counts into the PDF,
//! so this never multiplies copies again. Nothing here logs or returns PDF
//! bytes; only short, human-readable error messages leave the Rust side.

use std::path::{Path, PathBuf};
#[cfg(any(windows, unix))]
use std::process::Command;
use std::sync::atomic::{AtomicU32, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use base64::{engine::general_purpose::STANDARD, Engine as _};

#[cfg(windows)]
use std::os::windows::process::CommandExt;
#[cfg(windows)]
use std::process::Output;

/// Distinguishes two prints started within the same clock tick. The OS timer
/// used below is not guaranteed to advance between consecutive calls.
static TEMP_SEQUENCE: AtomicU32 = AtomicU32::new(0);

/// Hides the console window that would otherwise flash when spawning
/// PowerShell from a GUI application.
#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

const PDF_MAGIC: &[u8] = b"%PDF-";
/// PDF header bytes may legally appear within the first 1024 bytes.
const PDF_HEADER_SEARCH: usize = 1024;
/// Keeps the temporary path well below Windows' 260-character limit even after
/// the unique prefix and `%TEMP%` are prepended.
const MAX_FILE_NAME_CHARS: usize = 120;

/// Lists installed printers, sorted for stable UI ordering.
#[tauri::command]
pub async fn list_printers() -> Result<Vec<String>, String> {
    tauri::async_runtime::spawn_blocking(query_printers)
        .await
        .map_err(|error| format!("读取打印机列表失败：{error}"))?
}

/// Prints an already-rendered PDF. `printer` selects a specific device; when it
/// is `None` the operating system's default printer is used.
#[tauri::command]
pub async fn print_pdf(
    pdf_base64: String,
    file_name: String,
    printer: Option<String>,
) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        print_pdf_blocking(&pdf_base64, &file_name, printer.as_deref())
    })
    .await
    .map_err(|error| format!("打印任务执行失败：{error}"))?
}

fn print_pdf_blocking(
    pdf_base64: &str,
    file_name: &str,
    printer: Option<&str>,
) -> Result<(), String> {
    let bytes = decode_pdf_base64(pdf_base64)?;
    let path = temp_pdf_path(file_name);
    std::fs::write(&path, &bytes).map_err(|error| format!("写入临时打印文件失败：{error}"))?;

    let result = send_pdf_to_printer(&path, printer);
    if result.is_err() {
        // The OS never accepted the job, so removing the file cannot break a
        // print. On success the file is intentionally kept: the PDF handler
        // (Acrobat, Edge, SumatraPDF, ...) may read it after this returns.
        let _ = std::fs::remove_file(&path);
    }
    result
}

/// Opens a rendered PDF with the OS viewer. On Windows the bundled
/// SumatraPDF is used when no PDF handler is registered.
#[tauri::command]
pub async fn open_pdf(pdf_base64: String, file_name: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || open_pdf_blocking(&pdf_base64, &file_name))
        .await
        .map_err(|error| format!("打开 PDF 任务执行失败：{error}"))?
}

/// Saves a rendered PDF through the OS save dialog. Returns the destination
/// path, or `None` when the user cancels.
#[tauri::command]
pub async fn save_pdf(
    pdf_base64: String,
    file_name: String,
) -> Result<Option<String>, String> {
    tauri::async_runtime::spawn_blocking(move || save_pdf_blocking(&pdf_base64, &file_name))
        .await
        .map_err(|error| format!("保存 PDF 任务执行失败：{error}"))?
}

fn open_pdf_blocking(pdf_base64: &str, file_name: &str) -> Result<(), String> {
    let bytes = decode_pdf_base64(pdf_base64)?;
    let path = temp_pdf_path(file_name);
    std::fs::write(&path, &bytes).map_err(|error| format!("写入临时 PDF 文件失败：{error}"))?;

    match open_pdf_file(&path) {
        Ok(()) => Ok(()),
        Err(error) => {
            // Nothing is reading the file because opening failed.
            let _ = std::fs::remove_file(&path);
            Err(error)
        }
    }
}

fn save_pdf_blocking(pdf_base64: &str, file_name: &str) -> Result<Option<String>, String> {
    let bytes = decode_pdf_base64(pdf_base64)?;
    let suggested = sanitize_pdf_file_name(file_name);
    match choose_save_path(&suggested)? {
        Some(path) => {
            let destination = with_pdf_extension(path);
            std::fs::write(&destination, &bytes)
                .map_err(|error| format!("写入 PDF 失败：{error}"))?;
            Ok(Some(destination.to_string_lossy().into_owned()))
        }
        None => Ok(None),
    }
}

/// Save-file dialogs may return a name without an extension.
fn with_pdf_extension(path: PathBuf) -> PathBuf {
    let has_pdf = path
        .extension()
        .and_then(|extension| extension.to_str())
        .map(|extension| extension.eq_ignore_ascii_case("pdf"))
        .unwrap_or(false);
    if has_pdf {
        return path;
    }
    let mut raw = path.into_os_string();
    raw.push(".pdf");
    PathBuf::from(raw)
}

/// Command used to launch a detached viewer. Its stdio is nulled so the child
/// never holds the desktop application's handles.
#[cfg(any(windows, unix))]
fn detached_command(program: impl AsRef<std::ffi::OsStr>) -> Command {
    let mut command = Command::new(program);
    command
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null());
    command
}

/// Decodes the rendered PDF and rejects anything that is clearly not a PDF.
/// Error strings never contain the payload.
fn decode_pdf_base64(pdf_base64: &str) -> Result<Vec<u8>, String> {
    let compact: String = pdf_base64
        .chars()
        .filter(|character| !character.is_whitespace())
        .collect();
    if compact.is_empty() {
        return Err("PDF 数据为空".to_string());
    }
    let bytes = STANDARD
        .decode(&compact)
        .map_err(|_| "PDF 数据不是有效的 Base64".to_string())?;
    if !looks_like_pdf(&bytes) {
        return Err("文件内容不是有效的 PDF".to_string());
    }
    Ok(bytes)
}

fn looks_like_pdf(bytes: &[u8]) -> bool {
    let head = &bytes[..bytes.len().min(PDF_HEADER_SEARCH)];
    head.windows(PDF_MAGIC.len())
        .any(|window| window == PDF_MAGIC)
}

/// Produces a safe file name: strips any directory component, replaces
/// characters Windows rejects, removes trailing dots/spaces, caps the length
/// and guarantees a `.pdf` extension.
fn sanitize_pdf_file_name(raw: &str) -> String {
    let base = raw
        .trim()
        .rsplit(|character| character == '/' || character == '\\')
        .next()
        .unwrap_or("");

    let mut cleaned = String::with_capacity(base.len());
    for character in base.chars() {
        if character.is_control()
            || matches!(character, '<' | '>' | ':' | '"' | '|' | '?' | '*')
        {
            cleaned.push('_');
        } else {
            cleaned.push(character);
        }
    }

    let cleaned = cleaned
        .trim_matches(|character: char| character == '.' || character == ' ')
        .to_string();
    let mut name: String = cleaned.chars().take(MAX_FILE_NAME_CHARS).collect();
    if name.is_empty() {
        name.push_str("print");
    }
    if !name.to_ascii_lowercase().ends_with(".pdf") {
        name.push_str(".pdf");
    }
    name
}

/// Builds a unique path under the OS temp directory so concurrent prints of
/// the same document never overwrite each other.
fn temp_pdf_path(file_name: &str) -> PathBuf {
    let sanitized = sanitize_pdf_file_name(file_name);
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_nanos())
        .unwrap_or(0);
    let sequence = TEMP_SEQUENCE.fetch_add(1, Ordering::Relaxed);
    let unique = format!(
        "stockforge-print-{}-{nanos}-{sequence}-{sanitized}",
        std::process::id()
    );
    std::env::temp_dir().join(unique)
}

/* ------------------------------------------------------------------ */
/* Windows: PowerShell + Start-Process                                */
/* ------------------------------------------------------------------ */

#[cfg(windows)]
fn query_printers() -> Result<Vec<String>, String> {
    // Printer display names are frequently localized. Windows PowerShell
    // writes redirected stdout in the console code page (GB2312 on a Chinese
    // Windows), so force UTF-8 before emitting names.
    let script = concat!(
        "$ErrorActionPreference = 'Stop'; ",
        "try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch { }; ",
        "Get-Printer | Select-Object -ExpandProperty Name",
    );
    let output = powershell(script)
        .output()
        .map_err(|error| format!("无法调用 PowerShell：{error}"))?;
    if !output.status.success() {
        return Err(format!(
            "读取打印机列表失败：{}",
            describe_failure(&output)
        ));
    }

    let stdout = String::from_utf8_lossy(&output.stdout);
    let mut names: Vec<String> = stdout
        .lines()
        .map(|line| line.trim_end_matches('\r').trim().to_string())
        .filter(|line| !line.is_empty())
        .collect();
    names.sort_by(|left, right| left.to_lowercase().cmp(&right.to_lowercase()));
    names.dedup();
    Ok(names)
}

/// Finds a bundled SumatraPDF next to the application executable, in a
/// `tools` subdirectory, or in `../tools` (the layout used by the installer).
#[cfg(windows)]
fn find_sumatra_exe() -> Option<PathBuf> {
    let executable = std::env::current_exe().ok()?;
    let directory = executable.parent()?;
    let mut candidates = vec![
        directory.join("SumatraPDF.exe"),
        directory.join("tools").join("SumatraPDF.exe"),
    ];
    if let Some(parent) = directory.parent() {
        candidates.push(parent.join("tools").join("SumatraPDF.exe"));
    }
    candidates.into_iter().find(|candidate| candidate.is_file())
}

/// Prints through SumatraPDF. This avoids depending on whichever PDF handler
/// the user happens to have registered for the `PrintTo` verb.
#[cfg(windows)]
fn print_with_sumatra(
    executable: &Path,
    path: &Path,
    printer: Option<&str>,
) -> Result<(), String> {
    let mut command = Command::new(executable);
    match printer.map(|name| name.trim()).filter(|name| !name.is_empty()) {
        Some(printer) => {
            command.arg("-print-to").arg(printer);
        }
        None => {
            command.arg("-print-to-default");
        }
    }
    let output = command
        .arg("-silent")
        .arg("-exit-when-done")
        .arg(path)
        .creation_flags(CREATE_NO_WINDOW)
        .output()
        .map_err(|error| format!("无法启动 SumatraPDF：{error}"))?;
    if !output.status.success() {
        let code = output
            .status
            .code()
            .map(|code| code.to_string())
            .unwrap_or_else(|| "未知".to_string());
        return Err(format!("SumatraPDF 退出码 {code}"));
    }
    Ok(())
}

#[cfg(windows)]
fn send_pdf_to_printer(path: &Path, printer: Option<&str>) -> Result<(), String> {
    let sumatra_error = if let Some(executable) = find_sumatra_exe() {
        match print_with_sumatra(&executable, path, printer) {
            Ok(()) => return Ok(()),
            Err(error) => Some(error),
        }
    } else {
        None
    };

    match send_pdf_via_powershell(path, printer) {
        Ok(()) => Ok(()),
        Err(powershell_error) => match sumatra_error {
            Some(sumatra_error) => Err(format!(
                "{powershell_error}；SumatraPDF 备用方案失败：{sumatra_error}"
            )),
            None => Err(powershell_error),
        },
    }
}

#[cfg(windows)]
fn send_pdf_via_powershell(path: &Path, printer: Option<&str>) -> Result<(), String> {
    let file = ps_quote(&path.to_string_lossy());
    let action = match printer.map(|name| name.trim()).filter(|name| !name.is_empty()) {
        Some(name) => format!(
            "Start-Process -FilePath {file} -Verb PrintTo -ArgumentList @({}) -ErrorAction Stop",
            ps_quote(name)
        ),
        None => format!("Start-Process -FilePath {file} -Verb Print -ErrorAction Stop"),
    };
    let script = format!(
        "$ErrorActionPreference = 'Stop'; \
         try {{ [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 }} catch {{ }}; \
         try {{ {action} }} \
         catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}"
    );

    let output = powershell(&script)
        .output()
        .map_err(|error| format!("无法调用 PowerShell：{error}"))?;
    if !output.status.success() {
        return Err(format!("系统打印失败：{}", describe_failure(&output)));
    }
    Ok(())
}

#[cfg(windows)]
fn open_pdf_file(path: &Path) -> Result<(), String> {
    let file = ps_quote(&path.to_string_lossy());
    let script = format!(
        "$ErrorActionPreference = 'Stop'; \
         try {{ [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 }} catch {{ }}; \
         try {{ Start-Process -FilePath {file} -ErrorAction Stop }} \
         catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}"
    );
    let output = powershell(&script)
        .output()
        .map_err(|error| format!("无法调用 PowerShell：{error}"))?;
    if output.status.success() {
        return Ok(());
    }
    let os_error = describe_failure(&output);

    if let Some(executable) = find_sumatra_exe() {
        return detached_command(executable)
            .arg(path)
            .creation_flags(CREATE_NO_WINDOW)
            .spawn()
            .map(|_| ())
            .map_err(|error| {
                format!("无法打开 PDF：{os_error}（SumatraPDF 备用方案失败：{error}）")
            });
    }
    Err(format!("无法打开 PDF：{os_error}"))
}

#[cfg(windows)]
fn choose_save_path(suggested_name: &str) -> Result<Option<PathBuf>, String> {
    let file_name = ps_quote(suggested_name);
    let script = format!(
        "$ErrorActionPreference = 'Stop'; \
         try {{ [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 }} catch {{ }}; \
         Add-Type -AssemblyName System.Windows.Forms; \
         $dialog = New-Object System.Windows.Forms.SaveFileDialog; \
         $dialog.Filter = 'PDF 文件 (*.pdf)|*.pdf'; \
         $dialog.DefaultExt = 'pdf'; \
         $dialog.AddExtension = $true; \
         $dialog.FileName = {file_name}; \
         $dialog.Title = '保存 PDF'; \
         if ($dialog.ShowDialog() -ne [System.Windows.Forms.DialogResult]::OK) {{ exit 2 }}; \
         [Console]::Out.WriteLine($dialog.FileName)"
    );
    let output = powershell(&script)
        .output()
        .map_err(|error| format!("无法打开保存对话框：{error}"))?;
    if output.status.code() == Some(2) {
        return Ok(None);
    }
    if !output.status.success() {
        return Err(format!("保存 PDF 失败：{}", describe_failure(&output)));
    }
    let chosen = String::from_utf8_lossy(&output.stdout).trim().to_string();
    if chosen.is_empty() {
        return Ok(None);
    }
    Ok(Some(PathBuf::from(chosen)))
}

/// Runs PowerShell with no visible console. `CREATE_NO_WINDOW` is used
/// instead of `-WindowStyle Hidden`: the latter needs an existing console and
/// fails when the parent is a GUI process such as Tauri. `-STA` is required by
/// `System.Windows.Forms.SaveFileDialog`.
#[cfg(windows)]
fn powershell(script: &str) -> Command {
    let mut command = Command::new("powershell.exe");
    command.args([
        "-NoLogo",
        "-NoProfile",
        "-STA",
        "-NonInteractive",
        "-ExecutionPolicy",
        "Bypass",
        "-Command",
        script,
    ]);
    command.creation_flags(CREATE_NO_WINDOW);
    command
}

/// PowerShell single-quoted string literal. A single quote is escaped by
/// doubling it, which keeps paths and printer names from being interpreted as
/// script text.
#[cfg(any(windows, test))]
fn ps_quote(value: &str) -> String {
    format!("'{}'", value.replace('\'', "''"))
}

#[cfg(windows)]
fn describe_failure(output: &Output) -> String {
    let stderr = String::from_utf8_lossy(&output.stderr);
    let detail = stderr.trim();
    if detail.is_empty() {
        match output.status.code() {
            Some(code) => format!("PowerShell 退出码 {code}"),
            None => "PowerShell 进程异常终止".to_string(),
        }
    } else {
        detail.to_string()
    }
}

/* ------------------------------------------------------------------ */
/* Linux / macOS: CUPS `lp`                                           */
/* ------------------------------------------------------------------ */

#[cfg(unix)]
fn query_printers() -> Result<Vec<String>, String> {
    let output = match Command::new("lpstat").arg("-a").output() {
        Ok(output) => output,
        // `lpstat` is missing when CUPS client tools are not installed; an
        // empty list simply means "use the system default".
        Err(_) => return Ok(Vec::new()),
    };
    if !output.status.success() {
        return Ok(Vec::new());
    }

    let stdout = String::from_utf8_lossy(&output.stdout);
    let mut names: Vec<String> = stdout
        .lines()
        .filter_map(|line| line.split_whitespace().next())
        .map(|name| name.trim_end_matches(':').to_string())
        .filter(|name| !name.is_empty())
        .collect();
    names.sort();
    names.dedup();
    Ok(names)
}

#[cfg(unix)]
fn send_pdf_to_printer(path: &Path, printer: Option<&str>) -> Result<(), String> {
    let mut command = Command::new("lp");
    if let Some(name) = printer.map(|name| name.trim()).filter(|name| !name.is_empty()) {
        command.arg("-d").arg(name);
    }
    let output = command
        .arg(path)
        .output()
        .map_err(|error| format!("无法调用 lp 命令：{error}"))?;
    if !output.status.success() {
        let stderr = String::from_utf8_lossy(&output.stderr);
        let detail = if stderr.trim().is_empty() {
            match output.status.code() {
                Some(code) => format!("退出码 {code}"),
                None => "进程异常终止".to_string(),
            }
        } else {
            stderr.trim().to_string()
        };
        return Err(format!("发送打印任务失败：{detail}"));
    }
    Ok(())
}

#[cfg(target_os = "macos")]
const OPEN_COMMAND: &str = "open";
#[cfg(all(unix, not(target_os = "macos")))]
const OPEN_COMMAND: &str = "xdg-open";

#[cfg(unix)]
fn open_pdf_file(path: &Path) -> Result<(), String> {
    detached_command(OPEN_COMMAND)
        .arg(path)
        .spawn()
        .map(|_| ())
        .map_err(|error| format!("无法打开 PDF：{error}"))
}

#[cfg(unix)]
enum FileDialogResult {
    Chosen(PathBuf),
    Cancelled,
    Unavailable,
}

#[cfg(unix)]
fn choose_save_path(suggested_name: &str) -> Result<Option<PathBuf>, String> {
    let directory = unix_save_directory();
    let initial = directory.join(suggested_name).to_string_lossy().into_owned();

    let zenity_args = vec![
        "--file-selection".to_string(),
        "--save".to_string(),
        "--confirm-overwrite".to_string(),
        "--title=保存 PDF".to_string(),
        format!("--filename={initial}"),
    ];
    match run_unix_file_dialog("zenity", &zenity_args)? {
        FileDialogResult::Chosen(path) => return Ok(Some(path)),
        FileDialogResult::Cancelled => return Ok(None),
        FileDialogResult::Unavailable => {}
    }

    let kdialog_args = vec![initial, "PDF 文件 (*.pdf)".to_string()];
    match run_unix_file_dialog("kdialog", &kdialog_args)? {
        FileDialogResult::Chosen(path) => return Ok(Some(path)),
        FileDialogResult::Cancelled => return Ok(None),
        FileDialogResult::Unavailable => {}
    }

    // No native dialog available: write into Downloads/home and report it.
    Ok(Some(unique_destination(&directory, suggested_name)))
}

#[cfg(unix)]
fn run_unix_file_dialog(
    program: &str,
    args: &[String],
) -> Result<FileDialogResult, String> {
    let output = match Command::new(program)
        .args(args.iter().map(|value| value.as_str()))
        .output()
    {
        Ok(output) => output,
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
            return Ok(FileDialogResult::Unavailable);
        }
        Err(error) => return Err(format!("无法启动 {program}：{error}")),
    };
    match output.status.code() {
        Some(0) => {
            let chosen = String::from_utf8_lossy(&output.stdout).trim().to_string();
            if chosen.is_empty() {
                Ok(FileDialogResult::Cancelled)
            } else {
                Ok(FileDialogResult::Chosen(PathBuf::from(chosen)))
            }
        }
        // zenity/kdialog use exit code 1 for "cancel".
        Some(1) => Ok(FileDialogResult::Cancelled),
        _ => Ok(FileDialogResult::Unavailable),
    }
}

#[cfg(unix)]
fn unix_save_directory() -> PathBuf {
    if let Some(home) = std::env::var_os("HOME").map(PathBuf::from) {
        let downloads = home.join("Downloads");
        if downloads.is_dir() {
            return downloads;
        }
        return home;
    }
    std::env::temp_dir()
}

#[cfg(unix)]
fn unique_destination(directory: &Path, file_name: &str) -> PathBuf {
    let path = directory.join(file_name);
    if !path.exists() {
        return path;
    }
    let stem = path
        .file_stem()
        .and_then(|value| value.to_str())
        .unwrap_or("print");
    let extension = path
        .extension()
        .and_then(|value| value.to_str())
        .unwrap_or("pdf");
    for index in 1..10_000u32 {
        let candidate = directory.join(format!("{stem}-{index}.{extension}"));
        if !candidate.exists() {
            return candidate;
        }
    }
    let sequence = TEMP_SEQUENCE.fetch_add(1, Ordering::Relaxed);
    directory.join(format!("{stem}-{sequence}.{extension}"))
}

/* ------------------------------------------------------------------ */
/* Other targets                                                      */
/* ------------------------------------------------------------------ */

#[cfg(not(any(windows, unix)))]
fn query_printers() -> Result<Vec<String>, String> {
    Ok(Vec::new())
}

#[cfg(not(any(windows, unix)))]
fn send_pdf_to_printer(_path: &Path, _printer: Option<&str>) -> Result<(), String> {
    Err("当前操作系统不支持直接打印".to_string())
}

#[cfg(not(any(windows, unix)))]
fn open_pdf_file(_path: &Path) -> Result<(), String> {
    Err("当前操作系统不支持打开 PDF".to_string())
}

#[cfg(not(any(windows, unix)))]
fn choose_save_path(suggested_name: &str) -> Result<Option<PathBuf>, String> {
    Ok(Some(std::env::temp_dir().join(suggested_name)))
}

#[cfg(test)]
mod tests {
    use super::*;
    use base64::Engine as _;

    #[test]
    fn strips_directory_components() {
        assert_eq!(
            sanitize_pdf_file_name("C:\\temp\\报告:1.pdf"),
            "报告_1.pdf"
        );
        assert_eq!(sanitize_pdf_file_name("/tmp/report.pdf"), "report.pdf");
        assert_eq!(
            sanitize_pdf_file_name("..\\..\\windows\\system32\\x.pdf"),
            "x.pdf"
        );
    }

    #[test]
    fn replaces_characters_windows_rejects() {
        assert_eq!(
            sanitize_pdf_file_name("a<b>c:d\"e|f?g*h.pdf"),
            "a_b_c_d_e_f_g_h.pdf"
        );
    }

    #[test]
    fn falls_back_and_appends_pdf_extension() {
        assert_eq!(sanitize_pdf_file_name("   "), "print.pdf");
        assert_eq!(sanitize_pdf_file_name("invoice"), "invoice.pdf");
        assert_eq!(sanitize_pdf_file_name("invoice.PDF"), "invoice.PDF");
        assert_eq!(sanitize_pdf_file_name("name. "), "name.pdf");
    }

    #[test]
    fn appends_pdf_extension_to_saved_paths() {
        assert_eq!(
            with_pdf_extension(PathBuf::from("report")),
            PathBuf::from("report.pdf")
        );
        assert_eq!(
            with_pdf_extension(PathBuf::from("report.PDF")),
            PathBuf::from("report.PDF")
        );
        assert_eq!(
            with_pdf_extension(PathBuf::from("report.pdf")),
            PathBuf::from("report.pdf")
        );
    }

    #[test]
    fn caps_file_name_length() {
        let long = format!("{}.pdf", "a".repeat(500));
        let name = sanitize_pdf_file_name(&long);
        assert!(name.chars().count() <= MAX_FILE_NAME_CHARS + 4);
        assert!(name.ends_with(".pdf"));
    }

    #[test]
    fn unique_temp_paths_differ() {
        let first = temp_pdf_path("doc.pdf");
        let second = temp_pdf_path("doc.pdf");
        assert_ne!(first, second);
        let file = first.file_name().and_then(|name| name.to_str()).unwrap_or("");
        assert!(file.starts_with("stockforge-print-"));
        assert!(file.ends_with("-doc.pdf"));
    }

    #[test]
    fn decodes_valid_pdf_base64() {
        let encoded = STANDARD.encode(b"%PDF-1.7\nbody");
        let bytes = decode_pdf_base64(&encoded).expect("valid pdf");
        assert!(bytes.starts_with(PDF_MAGIC));
    }

    #[test]
    fn ignores_surrounding_whitespace_in_base64() {
        let encoded = STANDARD.encode(b"%PDF-1.7\nbody");
        let padded = format!("  {encoded}\n");
        assert!(decode_pdf_base64(&padded).is_ok());
    }

    #[test]
    fn rejects_empty_or_invalid_base64() {
        assert!(decode_pdf_base64("").is_err());
        assert!(decode_pdf_base64("   ").is_err());
        assert!(decode_pdf_base64("not base64!").is_err());
    }

    #[test]
    fn rejects_payloads_that_are_not_pdf() {
        let encoded = STANDARD.encode(b"hello world");
        assert!(decode_pdf_base64(&encoded).is_err());
    }

    #[test]
    fn quotes_powershell_literals() {
        assert_eq!(ps_quote("plain"), "'plain'");
        assert_eq!(ps_quote("O'Brien"), "'O''Brien'");
        assert_eq!(
            ps_quote("C:\\Temp\\a b.pdf"),
            "'C:\\Temp\\a b.pdf'"
        );
    }
}

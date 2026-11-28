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

/// Decodes the rendered PDF and rejects anything that is clearly not a PDF.
/// Error strings never contain the payload.
fn decode_pdf_base64(pdf_base64: &str) -> Result<Vec<u8>, String> {
    let compact: String = pdf_base64
        .chars()
        .filter(|character| !character.is_whitespace())
        .collect();
    if compact.is_empty() {
        return Err("打印失败：PDF 数据为空".to_string());
    }
    let bytes = STANDARD
        .decode(&compact)
        .map_err(|_| "打印失败：PDF 数据不是有效的 Base64".to_string())?;
    if !looks_like_pdf(&bytes) {
        return Err("打印失败：文件内容不是有效的 PDF".to_string());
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

#[cfg(windows)]
fn send_pdf_to_printer(path: &Path, printer: Option<&str>) -> Result<(), String> {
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

/// Runs PowerShell with no visible console. `CREATE_NO_WINDOW` is used
/// instead of `-WindowStyle Hidden`: the latter needs an existing console and
/// fails when the parent is a GUI process such as Tauri.
#[cfg(windows)]
fn powershell(script: &str) -> Command {
    let mut command = Command::new("powershell.exe");
    command.args([
        "-NoLogo",
        "-NoProfile",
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

//! Stable per-installation client id.
//!
//! The id is generated once and stored in the per-user config directory. It is
//! sent with every API request so the server can register, approve or revoke
//! this installation. It is not a secret and never leaves the machine except
//! as an opaque identifier.

use std::fs;
use std::path::PathBuf;

pub fn load_or_create() -> Result<String, String> {
    let dir = config_dir()?;
    fs::create_dir_all(&dir).map_err(|error| format!("create config dir: {error}"))?;
    let path = dir.join("client.id");

    if let Ok(existing) = fs::read_to_string(&path) {
        let trimmed = existing.trim();
        if is_valid(trimmed) {
            return Ok(trimmed.to_string());
        }
    }

    let id = uuid::Uuid::new_v4().simple().to_string();
    let temp = path.with_extension("id.tmp");
    fs::write(&temp, &id).map_err(|error| format!("write client id: {error}"))?;
    fs::rename(&temp, &path).map_err(|error| format!("commit client id: {error}"))?;
    Ok(id)
}

fn is_valid(value: &str) -> bool {
    let length = value.len();
    length >= 4
        && length <= 128
        && value.chars().all(|character| {
            character.is_ascii_alphanumeric() || matches!(character, '_' | '-' | '.' | ':')
        })
}

fn config_dir() -> Result<PathBuf, String> {
    #[cfg(windows)]
    {
        std::env::var("APPDATA")
            .map(|value| PathBuf::from(value).join("StockForge"))
            .map_err(|_| "APPDATA is not set".to_string())
    }
    #[cfg(target_os = "macos")]
    {
        std::env::var("HOME")
            .map(|value| {
                PathBuf::from(value)
                    .join("Library")
                    .join("Application Support")
                    .join("StockForge")
            })
            .map_err(|_| "HOME is not set".to_string())
    }
    #[cfg(all(unix, not(target_os = "macos")))]
    {
        if let Ok(value) = std::env::var("XDG_CONFIG_HOME") {
            if !value.trim().is_empty() {
                return Ok(PathBuf::from(value).join("stockforge"));
            }
        }
        std::env::var("HOME")
            .map(|value| PathBuf::from(value).join(".config").join("stockforge"))
            .map_err(|_| "HOME is not set".to_string())
    }
    #[cfg(not(any(windows, target_os = "macos", unix)))]
    {
        Err("unsupported platform".to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::is_valid;

    #[test]
    fn accepts_generated_ids() {
        assert!(is_valid("12345678abcdef001122334455667788"));
        assert!(is_valid("server-local"));
    }

    #[test]
    fn rejects_bad_ids() {
        assert!(!is_valid(""));
        assert!(!is_valid("abc"));
        assert!(!is_valid("has space"));
        assert!(!is_valid("bad/slash"));
    }
}

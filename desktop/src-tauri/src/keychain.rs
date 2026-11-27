use keyring::Entry;
use thiserror::Error;

use crate::http::{ClientError, ClientResult};

const SERVICE: &str = "com.stockforge.erp.desktop";
const ACCOUNT: &str = "refresh_token";

#[derive(Debug, Error)]
pub enum KeychainError {
    #[error("系统钥匙串操作失败：{0}")]
    Keyring(#[from] keyring::Error),
    #[error("钥匙串后台任务失败：{0}")]
    Task(String),
}

impl From<KeychainError> for ClientError {
    fn from(error: KeychainError) -> Self {
        ClientError::new("KEYCHAIN_ERROR", error.to_string())
    }
}

pub async fn save_refresh_token(token: &str) -> ClientResult<()> {
    let token = token.to_string();
    run_blocking(move || {
        let entry = new_entry()?;
        entry.set_password(&token)?;
        Ok(())
    })
    .await
}

pub async fn load_refresh_token() -> ClientResult<Option<String>> {
    run_blocking(|| {
        let entry = new_entry()?;
        match entry.get_password() {
            Ok(token) => Ok(Some(token)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(error) => Err(KeychainError::from(error)),
        }
    })
    .await
}

pub async fn delete_refresh_token() -> ClientResult<()> {
    run_blocking(|| {
        let entry = new_entry()?;
        match entry.delete_credential() {
            Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
            Err(error) => Err(KeychainError::from(error)),
        }
    })
    .await
}

fn new_entry() -> Result<Entry, KeychainError> {
    Entry::new(SERVICE, ACCOUNT).map_err(KeychainError::from)
}

async fn run_blocking<T, F>(job: F) -> ClientResult<T>
where
    T: Send + 'static,
    F: FnOnce() -> Result<T, KeychainError> + Send + 'static,
{
    let result = tokio::task::spawn_blocking(job)
        .await
        .map_err(|error| KeychainError::Task(error.to_string()))?;
    result.map_err(ClientError::from)
}

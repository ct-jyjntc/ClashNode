use once_cell::sync::Lazy;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::collections::VecDeque;
use std::fs::File;
use std::io::{BufRead, Error, Read};
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::sync::{Arc, Mutex};
use std::{fs, io, thread};
use tokio::sync::Mutex as AsyncMutex;
use warp::http::StatusCode;
use warp::{Filter, Rejection, Reply};

/// Local control port — offset from FlClash (47890) to avoid collisions.
const LISTEN_PORT: u16 = 47891;

#[derive(Debug, Deserialize, Serialize, Clone)]
pub struct StartParams {
    pub path: String,
    /// Single arg (FlClash-style). Prefer `args` for mihomo multi-flag launches.
    #[serde(default)]
    pub arg: String,
    #[serde(default)]
    pub args: Vec<String>,
    /// Working directory for the child process (mihomo `-d` home).
    #[serde(default)]
    pub cwd: Option<String>,
}

fn sha256_file<P: AsRef<std::path::Path>>(path: P) -> Result<String, Error> {
    let mut file = File::open(path)?;
    let mut hasher = Sha256::new();
    let mut buffer = [0; 4096];

    loop {
        let bytes_read = file.read(&mut buffer)?;
        if bytes_read == 0 {
            break;
        }
        hasher.update(&buffer[..bytes_read]);
    }

    Ok(format!("{:x}", hasher.finalize()))
}

static LOGS: Lazy<Arc<Mutex<VecDeque<String>>>> =
    Lazy::new(|| Arc::new(Mutex::new(VecDeque::with_capacity(100))));
static PROCESS: Lazy<Arc<Mutex<Option<std::process::Child>>>> =
    Lazy::new(|| Arc::new(Mutex::new(None)));
static CONTROL_LOCK: Lazy<AsyncMutex<()>> = Lazy::new(|| AsyncMutex::new(()));
static AUTH_SECRET: Lazy<String> = Lazy::new(load_auth_secret);

/// Shared secret file distributed by the Electron side at runtime.
/// macOS: ~/Library/Application Support/clashnode/helper-auth
/// Windows: %APPDATA%/clashnode/helper-auth
fn auth_secret_path() -> Option<PathBuf> {
    #[cfg(target_os = "windows")]
    {
        std::env::var_os("APPDATA").map(|d| PathBuf::from(d).join("clashnode").join("helper-auth"))
    }
    #[cfg(target_os = "macos")]
    {
        std::env::var_os("HOME").map(|h| {
            PathBuf::from(h)
                .join("Library/Application Support/clashnode")
                .join("helper-auth")
        })
    }
    #[cfg(all(unix, not(target_os = "macos")))]
    {
        std::env::var_os("HOME").map(|h| PathBuf::from(h).join(".config/clashnode").join("helper-auth"))
    }
}

fn load_auth_secret() -> String {
    auth_secret_path()
        .and_then(|p| fs::read_to_string(p).ok())
        .map(|s| s.trim().to_string())
        .unwrap_or_default()
}

fn check_auth(secret: Option<String>) -> Result<(), warp::Rejection> {
    let expected = &*AUTH_SECRET;
    // Dev builds / first-run without secret file skip the check.
    if expected.is_empty() {
        return Ok(());
    }
    match secret {
        Some(s) if s == *expected => Ok(()),
        _ => Err(warp::reject::custom(Unauthorized)),
    }
}

#[derive(Debug)]
struct Unauthorized;
impl warp::reject::Reject for Unauthorized {}

async fn handle_rejection(err: Rejection) -> Result<impl Reply, std::convert::Infallible> {
    if err.find::<Unauthorized>().is_some() {
        return Ok(warp::reply::with_status("unauthorized", StatusCode::UNAUTHORIZED));
    }
    Ok(warp::reply::with_status(
        "bad request",
        StatusCode::BAD_REQUEST,
    ))
}

/// Copy the validated binary into a helper-private dir and verify the copy,
/// closing the TOCTOU window between hash check and spawn.
fn prepare_private_binary(src: &str, token: &str) -> Result<PathBuf, String> {
    let dir = std::env::temp_dir().join("clashnode-helper-bin");
    fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        let _ = fs::set_permissions(&dir, std::fs::Permissions::from_mode(0o700));
    }
    let name = std::path::Path::new(src)
        .file_name()
        .map(|n| n.to_string_lossy().into_owned())
        .unwrap_or_else(|| "mihomo".to_string());
    let dst = dir.join(name);
    fs::copy(src, &dst).map_err(|e| e.to_string())?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&dst, std::fs::Permissions::from_mode(0o755)).map_err(|e| e.to_string())?;
        if !token.is_empty() {
            let copied = sha256_file(&dst).unwrap_or_default();
            if copied != token {
                let _ = fs::remove_file(&dst);
                return Err("hash mismatch after private copy".to_string());
            }
        }
    }
    Ok(dst)
}

fn start(start_params: StartParams) -> String {
    let token = env!("TOKEN");
    // Release builds: only allow the mihomo binary whose SHA256 was baked in as TOKEN.
    if !cfg!(debug_assertions) {
        let sha256 = sha256_file(start_params.path.as_str()).unwrap_or_default();
        if sha256 != token {
            return format!(
                "The SHA256 hash of the program requesting execution is: {}. \
                 The helper program only allows execution of applications with the SHA256 hash: {}.",
                sha256, token
            );
        }
    } else if !token.is_empty() {
        let sha256 = sha256_file(start_params.path.as_str()).unwrap_or_default();
        if sha256 != token {
            return format!("hash mismatch: {} != {}", sha256, token);
        }
    }

    let private_path = match prepare_private_binary(&start_params.path, token) {
        Ok(p) => p,
        Err(e) => return e,
    };
    if !token.is_empty() {
        let final_hash = sha256_file(&private_path).unwrap_or_default();
        if final_hash != token {
            return format!("hash mismatch before spawn: {} != {}", final_hash, token);
        }
    }

    stop_inner();

    let mut cmd = Command::new(&private_path);
    if let Some(cwd) = start_params.cwd.as_ref().filter(|s| !s.is_empty()) {
        cmd.current_dir(cwd);
    }
    cmd.stderr(Stdio::piped()).stdout(Stdio::null());

    if !start_params.args.is_empty() {
        cmd.args(&start_params.args);
    } else if !start_params.arg.is_empty() {
        cmd.arg(&start_params.arg);
    }

    let mut process = PROCESS.lock().unwrap_or_else(|e| e.into_inner());
    match cmd.spawn() {
        Ok(child) => {
            *process = Some(child);
            if let Some(ref mut child) = *process {
                if let Some(stderr) = child.stderr.take() {
                    let reader = io::BufReader::new(stderr);
                    thread::spawn(move || {
                        for line in reader.lines() {
                            match line {
                                Ok(output) => log_message(output),
                                Err(_) => break,
                            }
                        }
                    });
                }
            }
            "".to_string()
        }
        Err(e) => {
            log_message(e.to_string());
            e.to_string()
        }
    }
}

pub fn stop_inner() {
    let mut process = PROCESS.lock().unwrap_or_else(|e| e.into_inner());
    if let Some(mut child) = process.take() {
        let _ = child.kill();
        let _ = child.wait();
    }
    *process = None;
}

fn stop() -> impl Reply {
    stop_inner();
    "".to_string()
}

fn log_message(message: String) {
    let mut log_buffer = LOGS.lock().unwrap_or_else(|e| e.into_inner());
    if log_buffer.len() == 100 {
        log_buffer.pop_front();
    }
    log_buffer.push_back(format!("{}\n", message));
}

fn get_logs() -> impl Reply {
    let log_buffer = LOGS.lock().unwrap_or_else(|e| e.into_inner());
    let value = log_buffer
        .iter()
        .cloned()
        .collect::<Vec<String>>()
        .join("\n");
    warp::reply::with_header(value, "Content-Type", "text/plain")
}

fn auth_header() -> impl Filter<Extract = (Option<String>,), Error = Rejection> + Clone {
    warp::header::optional::<String>("x-helper-auth")
}

pub async fn run_service() -> anyhow::Result<()> {
    let api_ping = warp::get().and(warp::path("ping")).map(|| "pong");

    let api_start = warp::post()
        .and(warp::path("start"))
        .and(warp::body::content_length_limit(64 * 1024))
        .and(warp::body::json())
        .and(auth_header())
        .and_then(|params: StartParams, secret: Option<String>| async move {
            check_auth(secret)?;
            let _guard = CONTROL_LOCK.lock().await;
            Ok::<_, Rejection>(start(params))
        });

    let api_stop = warp::post()
        .and(warp::path("stop"))
        .and(auth_header())
        .and_then(|secret: Option<String>| async move {
            check_auth(secret)?;
            let _guard = CONTROL_LOCK.lock().await;
            Ok::<_, Rejection>(stop())
        });

    let api_logs = warp::get()
        .and(warp::path("logs"))
        .and(auth_header())
        .and_then(|secret: Option<String>| async move {
            check_auth(secret)?;
            Ok::<_, Rejection>(get_logs())
        });

    warp::serve(api_ping.or(api_start).or(api_stop).or(api_logs).recover(handle_rejection))
        .run(([127, 0, 0, 1], LISTEN_PORT))
        .await;

    Ok(())
}

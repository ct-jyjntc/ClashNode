fn main() {
    let token = std::env::var("TOKEN").unwrap_or_default();
    let profile = std::env::var("PROFILE").unwrap_or_default();
    if profile == "release" && token.is_empty() {
        panic!("TOKEN env must be set to the mihomo SHA256 for release builds");
    }
    println!("cargo:rustc-env=TOKEN={}", token);
    println!("cargo:rerun-if-env-changed=TOKEN");
}

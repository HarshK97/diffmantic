pub fn validate_port(port: u16) -> Result<u16, &'static str> {
    if port == 0 {
        return Err("port must be non-zero");
    }
    Ok(port)
}

pub fn default_host() -> &'static str {
    "127.0.0.1"
}

pub fn default_timeout() -> u64 {
    30
}

pub fn process(port: u16) -> Result<u16, &'static str> {
    validate_port(port)?;
    Ok(port)
}

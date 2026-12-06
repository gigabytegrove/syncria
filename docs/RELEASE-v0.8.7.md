# Syncria v0.8.7

Security maintenance release.

- Prefer hybrid X25519/ML-KEM-768 key establishment on the application HTTP client while retaining classical TLS interoperability.
- Preserve existing sync jobs, configuration and in-app updater compatibility.
- Ship Linux, Windows and macOS binaries plus AMD64 and ARM64 Docker archive fallbacks with SHA-256 checksums.

This change does not replace SSH authentication or certificate signatures with post-quantum algorithms.

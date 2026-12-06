# Syncria v0.8.8 — Updater reliability

- Discover the latest published stable GitHub release rather than an arbitrary Git tag.
- Use the public release asset downloads; never send API credentials to asset or CDN hosts.
- Recover from REST API throttling using the public latest-release redirect and verified release manifest.
- Validate asset size, published digest when supplied, SHA-256 checksums and safe redirect destinations before staging.
- Preserve the previous executable before atomically installing the verified candidate.
- Preserve existing configuration, file index, sync jobs, container launcher, and hybrid TLS security support.

The normal in-app updater remains the primary update mechanism. If an older updater cannot retrieve the release, use the existing Advanced options → Manual installation with the platform binary and SHA256SUMS once. No new updater service is required.

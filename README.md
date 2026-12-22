# ArcMD Community Plugins

Community plugin catalog maintained by [expoli](https://github.com/expoli) for our [ArcMD fork](https://github.com/expoli/ArcMD). This repository builds on [Ciao1019/arcmd-plugins](https://github.com/Ciao1019/arcmd-plugins); upstream plugins and their licenses are retained.

## Plugins

- `plugins/publisher` (`dev.arcmd.publisher`) — WeChat article themes, custom CSS, rich-text copy, draft creation/update, and Xiaohongshu PNG cards. [Usage and limitations](plugins/publisher/README.md).
- `plugins/cloud-sync` (`dev.arcmd.cloud-sync`) — Incremental three-way sync via S3-compatible storage or WebDAV.
- `plugins/image-host` (`dev.arcmd.image-host`) — Upload pasted/dropped images to S3 or custom HTTP image hosts.

Publisher requires the rich-output host implementation on the [`feat/publish-plugin-host` branch](https://github.com/expoli/ArcMD/tree/feat/publish-plugin-host). A stock ArcMD 0.8.4 installation does not implement that protocol; installing the plugin alone is insufficient. The manifest's `engine` field is descriptive in the current host and does not replace this compatibility check.

## Install and Update

Our catalog is:

```text
https://github.com/expoli/arcmd-plugins/releases/download/catalog/index.json
```

In the matching ArcMD fork, configure this URL as the custom plugin catalog in the plugin/update settings. The CLI provides the same configuration:

```sh
arcmd plugin:registry url=https://github.com/expoli/arcmd-plugins/releases/download/catalog/index.json
arcmd plugin:install source=dev.arcmd.publisher
arcmd plugin:update check
arcmd plugin:update id=dev.arcmd.publisher
```

The existing `ARCMD_PLUGIN_REGISTRY` environment variable takes precedence over the saved preference. When ArcMD is already open, CLI operations are routed to that running window, so it must be running the matching fork.

The Plugins page supports manual updates and optional automatic updates. Automatic updates only install releases with no additional permissions. Settings, credentials and draft associations are stored separately from installed plugin files.

Alternatively, download a plugin ZIP from [Releases](https://github.com/expoli/arcmd-plugins/releases) and use **Library → Plugins → Install from local ZIP**. Subsequent updates are discovered by plugin ID in the configured catalog.

## Release Architecture

- Each plugin version has an immutable release tagged `<id>-v<version>` with `<id>-<version>.zip`.
- The rolling `catalog` release contains `index.json`; downloads are verified against its SHA-256 values.
- GitHub Actions derives release download URLs from `github.repository`, so forks publish links to their own assets.
- Update a plugin's version whenever its packaged source, metadata or bundled documentation changes.
- Initial dogfood releases may point at a reviewed development branch before its pull request is merged. These do not imply an upstream release or merge.

## Local Build and Test

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go vet ./...
go run ./scripts/build_catalog.go -out dist \
  -base-url https://github.com/expoli/arcmd-plugins/releases/download
```

Outputs are `dist/<id>-<version>.zip`, `dist/index.json`, and `dist/releases.tsv`. `community/` remains reserved for external listing manifests; the current builder compiles the plugins maintained under `plugins/`.

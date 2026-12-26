# AzzuraPanel

[Bahasa Indonesia](README.md) · **English**

**Turn an old TV box into a home server.** AzzuraPanel is a light server panel for TV boxes and small arm64 devices. It is a single program with a phone-friendly web interface, an API, and an MCP server built in. The panel itself uses 15 to 20 MB of RAM.

[![AzzuraPanel overview page](situs/gambar/en-ringkasan.webp)](https://dypras666.github.io/azzurapanel/en/)

**[Try the live demo in your browser](https://dypras666.github.io/azzurapanel/en/)**: the real panel with sample data, no sign-up.

## What it does

- **Apps:** run Bun, PHP, Next.js, and Go apps, each with its own RAM limit and logs.
- **Databases:** run several MariaDB servers side by side, with daily backups. PostgreSQL, Valkey, and Mosquitto are available as plugins.
- **Containers:** run ready-made images such as Nginx or Redis with Podman.
- **Domains:** put apps on the internet through Cloudflare Tunnel, without a public IP.
- **Security:** firewall, WAF, and two-step verification.
- **API and MCP:** control the panel from your own scripts or an AI assistant.
- **Two languages:** Indonesian and English.

You choose which parts to turn on. Parts you don't use take no RAM.

## What it runs

| For your apps | Versions |
| --- | --- |
| PHP | **8.3**, **8.4**, **8.5**, and **8.6**, chosen per app. Includes OPcache, Composer 2, and extensions such as MySQL, SQLite, Redis, GD, intl, and SOAP. Works with Laravel |
| JavaScript and TypeScript | **Bun 1.3.9** up to the latest, chosen per app |
| Next.js | `standalone` builds, run with **Node.js 24** |
| Go | **1.27**, built on the device |
| Rust, C, and others | prebuilt programs for Linux arm64 |
| Containers | arm64 images from Docker Hub and other registries, with Podman |

| Databases and services | Versions |
| --- | --- |
| MariaDB | **11.8** from Debian as the main server. You can add **10.11**, **11.4**, **11.8**, **12.3**, and **13.1**, running side by side |
| PostgreSQL | **16**, **17**, **18**, and **19** |
| Valkey (Redis replacement) | **9.2** |
| Mosquitto (MQTT) | **2.1** |
| AzzrMySqlRust | a database written in Rust that speaks MySQL 8 |
| AzzrPgRust | equivalent to PostgreSQL 18, written in Rust, still in beta |

MariaDB and Bun follow their official release lists, so the panel may offer newer versions than this table. Everything in the second table except MariaDB is installed from the **Plugin** page.

## Supported devices

You need an **arm64 (64-bit)** processor, **Debian 13 (trixie)** or a derivative such as Armbian, and **systemd**. The panel is made for devices with 1 to 2 GB of RAM.

| Device | Status |
| --- | --- |
| Fiberhome HG680P TV box (Amlogic S905X, 2 GB RAM) with Armbian | Tested |
| Other Amlogic TV boxes that run 64-bit Armbian (S905X, S905W, S905X2, and similar) | Should work, not tested |
| Raspberry Pi 3, 4, 5, Orange Pi, and other arm64 boards with Debian 13 | Should work, not tested |
| arm64 VPS with Debian 13 | Should work, not tested |
| 32-bit systems (armhf) and x86 PCs or servers | Not supported |

Got it running on something else? Please [open an issue](https://github.com/dypras666/azzurapanel/issues/new) with the device name, so it can be added to this table.

## Install

Before you start, you need:

- A supported device that already runs Debian 13 or Armbian based on Debian 13. On TV boxes, Armbian usually runs from a microSD card.
- About 300 MB of free space on the system storage. Some parts need more, such as MariaDB (200 MB) and containers (110 MB).
- An internet connection on the device.
- Terminal access as root or through `sudo`, usually over SSH.
- A phone or PC on the same network.

1. **Run the installer** in the device's terminal:

   ```sh
   curl -fsSL https://github.com/dypras666/azzurapanel/releases/latest/download/pasang.sh | sudo bash
   ```

   It checks the device, downloads the latest release, verifies its SHA-256 checksum, and shows the panel address. The installer's messages are in Indonesian. You can [read the script](pasang.sh) first.
2. **Open the address** (port 8088) on your phone or PC. The panel follows your browser's language, and you can change it in the language list on the first page. Then create a password.
3. **Choose the parts you want:** apps, databases, containers, domains, and terminal. Packages are downloaded only when you choose them, and you can change this later.
4. **Create your first app or database**, or install a plugin from the **Plugin** page.
5. **Put it on the internet, if you need to.** Connect Cloudflare on the **Domain** page.

After that, the panel updates itself from the releases in this repository.

If the device has WiFi, the installer also shows the name and password of an **emergency hotspot**. The device turns on this WiFi when it can't find a network, for example after you move it. You can then still open the panel at `http://10.77.0.1:8088`.

## How much can a TV box handle?

Two sample exam apps were load tested on a TV box that was also running the panel and other services:

| Sample app | Simulated students | Completed | Peak app RAM |
| --- | ---: | ---: | ---: |
| [cbt-go](contoh/cbt-go) (Go) | 5,000 | 5,000 | 77 MB |
| [cbt-rust](contoh/cbt-rust) (Rust) | 2,000 | 2,000 | 25.4 MB |

The students were simulated by one PC and WiFi was not part of the test. In a real classroom, the WiFi access point is likely to be the limit first. The two apps were tested in different ways, so don't use the table to compare Go with Rust.

[Try the exam app on a real TV box](https://dypras666.github.io/azzurapanel/en/apps/).

## Deploy a Next.js site

Build the site on your PC, then upload the result on the **Apps** page (**Create app**, then **Next.js site**). Set `output: 'standalone'` in `next.config`, then run this in the project folder:

```sh
npx next build
tar -czf site.tar.gz .next/standalone .next/static public
```

Leave out `public` if your project doesn't have that folder.

The site is served by [azzuranext](https://github.com/dypras666/azzuranext), a Rust program that answers almost all visitors from a cache on disk. On the HG680P, a small Next.js 16 site uses 56 MB of RAM, and cached pages are answered in 2 milliseconds.

## Deploy a Go app

Upload the source code as an archive (**Create app**, then **Go app**) or get it from GitHub. The project needs a `go.mod`, and the program must listen on the port in the `PORT` variable. The panel builds it on the device and runs the result directly. A small API uses 7 MB of RAM on the HG680P.

The build tools are downloaded once and take 112 MB of storage. The first build needs about two minutes and 340 MB of RAM. Later builds take a few seconds. The running program is replaced only if the build succeeds.

Libraries that need cgo can't be built on the device. Build those on your PC and choose **Prebuilt program** instead.

## Deploy a PHP app

Pack the project folder as a `.zip` or `.tar.gz` and upload it on the **Apps** page (**Create app**, then **PHP app**), or get it from GitHub. Visitors can only reach the `public` folder, or another folder that you enter as **Web folder**. If `public` has no index file, the project folder itself is served, so don't keep database backups there.

Projects that use Composer don't need to include the `vendor` folder. The libraries are installed on the device, and installed again only when `composer.json` or `composer.lock` changes. Laravel with 78 packages takes half a minute and 96 MB of RAM on the HG680P. Include `composer.lock` to get the same versions as on your PC, and so they don't have to be worked out on the device first. If the site uses Vite, also include `public/build` from `npm run build`, because that part isn't built on the device.

Run commands such as `php artisan migrate --force` in the **Command** section of the app's page. They run as the app's own user in its sandbox, not as root. A new Laravel project still needs an encryption key and database tables, and the commands that create them are already filled in there. If you choose a MariaDB database when you create the app, Laravel uses it right away. Otherwise it uses SQLite.

PHP 8.3, 8.4, 8.5, and 8.6 are available with OPcache and the common extensions, including MySQL, GD, and intl. Sites are served by [azzuraphp](https://github.com/dypras666/azzuraphp/blob/main/README.en.md) without a container or nginx, and `.htaccess` rules are applied. PHP workers start when a visitor arrives and stop after one idle minute.

PHP itself is [built for TV boxes](https://github.com/dypras666/azzuraphp-list). Turn off the extensions that an app doesn't use in its settings to save RAM.

## Keep database data on USB or a NAS

PostgreSQL, Valkey, Mosquitto, and additional MariaDB servers can keep their data on a USB disk (ext4, XFS, Btrfs, or F2FS) or on a NAS over NFS. Add the disk on the **Plugin** page under **Storage**, then choose it when you install the database. For an existing database, use **Move data**.

If the disk is disconnected, the database stops and never writes to the device's own storage. It starts again by itself when the disk is back.

PostgreSQL and MariaDB can also have replicas, on the same device or on another one. A replica doesn't replace a backup, because data deleted on the primary is deleted on the replica too. The [plugin guide](https://github.com/dypras666/azzurapanel/wiki/Plugin) has the details.

## Documentation

The full guide is in the [wiki](https://github.com/dypras666/azzurapanel/wiki), currently in Indonesian only: [Installing](https://github.com/dypras666/azzurapanel/wiki/Memasang) · [Parts of the panel](https://github.com/dypras666/azzurapanel/wiki/Bagian-panel) · [Plugins](https://github.com/dypras666/azzurapanel/wiki/Plugin) · [Security](https://github.com/dypras666/azzurapanel/wiki/Keamanan) · [Server commands](https://github.com/dypras666/azzurapanel/wiki/Perintah-di-server) · [API and MCP](https://github.com/dypras666/azzurapanel/wiki/API-dan-MCP) · [Development](https://github.com/dypras666/azzurapanel/wiki/Mengembangkan)

## Questions and bugs

Ask questions in [Q&A](https://github.com/dypras666/azzurapanel/discussions/categories/q-a), in English or Indonesian. Report bugs in the [issues](https://github.com/dypras666/azzurapanel/issues).

## License

[MIT](LICENSE)

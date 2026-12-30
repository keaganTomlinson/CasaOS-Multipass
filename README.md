# CasaOS-Multipass

An optional module for [ReCasaOS](https://github.com/ReCasaOS/CasaOS). It creates Ubuntu virtual machines with [Multipass](https://multipass.run), the same way [CasaOS-VirtManagement](https://github.com/ReCasaOS/CasaOS-VirtManagement) creates libvirt machines. A box that does not install it downloads nothing of it and shows no Multipass card.

This is the easy path. The `virt` module remains the full libvirt machines, with a console in the browser, snapshots, and USB.

## What it does

The service listens on a random loopback port and registers `/v2/multipass` with CasaOS-Gateway. It answers even when the Multipass snap is not installed yet, and says so. The dashboard draws the card from `GET /v2/multipass/card`. The page at `/v2/multipass/` is served by this module.

| Path | |
|---|---|
| `GET /v2/multipass/` | the page, without a token |
| `GET /v2/multipass/card` | the card the dashboard draws |
| `GET /v2/multipass/status` | KVM, whether the snap is installed, and the install and launch jobs |
| `POST /v2/multipass/install` | install `snapd` if it is missing, then `snap install multipass` |
| `GET /v2/multipass/images` | `multipass find` |
| `GET /v2/multipass/instances` | name, state, IPv4, release, CPUs, memory, disk |
| `POST /v2/multipass/instances` | launch, in the background, until the guest is ready |
| `POST /v2/multipass/instances/{name}/{start\|stop\|restart\|suspend}` | |
| `DELETE /v2/multipass/instances/{name}` | `delete`, then `purge` |
| `POST /v2/multipass/maintenance/prepare` | stop running instances for an OS upgrade |
| `GET /v2/multipass/maintenance/status` | `{"state":"ready"}` when they are stopped |
| `POST /v2/multipass/maintenance/resume` | start the ones that were running |

Commands are argv, never a shell. Instance names follow Multipass's own rule. An image has to be one `multipass find` offers. Guests are reached at their IP address. There is no console in the browser.

`module.json` asks apt for `snapd` only. Multipass itself is a snap from the Snap Store, which the catalogue does not pin or review. The module page's Install button calls `POST /install` once the module is running. If `snapd` is missing then, the install runs `apt-get` non-interactively.

## Install on a box

`casaos module install multipass` works once this module is in the [ReCasaOS modules catalogue](https://github.com/ReCasaOS/modules). A tag `vX.Y.Z` builds the amd64 and arm64 archives, writes `checksums.txt`, and attests both archives. The catalogue pull request pins that tag, its commit, and the two SHA-256 digests.

Until the catalogue lists it, on a Linux box that already runs ReCasaOS:

```sh
go build -o /usr/bin/casaos-multipass .
cp build/sysroot/usr/lib/systemd/system/casaos-multipass.service /usr/lib/systemd/system/
cp module.json /etc/casaos/modules/multipass.json
systemctl daemon-reload
systemctl enable --now casaos-multipass
```

The service listens first, then registers `/v2/multipass` with the gateway, retrying until the gateway answers. A missing `/var/run/casaos/management.url` is waited for, not treated as a reason to skip registration. Its address is written to `/var/run/casaos/multipass.url`.

The dashboard shows the Multipass card when `GET /v2/multipass/card` answers. Installing the module itself stays on the Modules window.

## Build and test

```sh
go test ./...
```

A live guest needs Linux and `/dev/kvm`. The tests use a fake Multipass CLI.

## Licence

Apache-2.0. See [LICENSE](LICENSE).

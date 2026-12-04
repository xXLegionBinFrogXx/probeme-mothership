# probeme-mothership

<p align="center">
  <img src="assets/logo.png" alt="Mothership — probe me" width="320">
</p>

A small Prometheus exporter: a lightweight Go daemon that serves host and GPU
metrics on a `/metrics` HTTP endpoint for Prometheus to scrape.

It's one consumer of [`libprobeme`](https://github.com/xXLegionBinFrogXx/libprobeme):
it loads `libprobeme_*.so` providers, ticks `collect_all` on an interval, and
exposes the results as `node_*` / `DCGM_FI_DEV_*` / `pme_*` series on `/metrics`. Go-side host
collectors add the hardware-health data libprobeme does not cover: CPU
identity/frequency/throttling, hwmon temperatures/fans/voltages (CPU, NVMe,
SATA, board), EDAC memory errors, SMART for NVMe/SATA/SAS drives, and ZFS.

## Metrics

| Family | Series | Conversion |
|---|---|---|
| `node_cpu_seconds_total` | labels `cpu`, `mode` | jiffies ÷ `clk_tck` |
| `node_memory_*_bytes` | MemTotal, MemFree, MemAvailable, Buffers, Cached, SwapTotal, SwapFree | as-is |
| `node_load1/5/15`, `node_boot_time_seconds` | — | as-is |
| `node_disk_*` | reads/writes completed + bytes + `time_seconds`, `io_now`, `io_time_seconds` | ms ÷ 1000 |
| `node_filesystem_*` | size/free/avail `_bytes`, files, files_free, readonly | skipped mounts excluded |
| `node_network_{receive,transmit}_*_total` | bytes, packets, errs, drop | as-is |
| `node_thermal_zone_temp` | labels `zone`, `type` | m°C ÷ 1000 |
| `DCGM_FI_DEV_*` | GPU_TEMP, POWER_USAGE, SM_CLOCK, GPU_UTIL, PSTATE; labels `gpu`, `UUID`, `device`, `modelName` | mW ÷ 1000 |
| `pme_*` | build_info, probe_age/skipped/timeouts, provider_duration/errors, series_dropped, snapshot_truncated | self-monitoring |

Host collectors (Go, no libprobeme needed; each off with `--collector.<name>=false`):

| Collector | Series | Source | Conversion |
|---|---|---|---|
| `cpu.info` | `node_cpu_info`, `node_cpu_scaling_frequency{,_min,_max}_hertz`, `node_cpu_frequency_{min,max}_hertz`, `node_cpu_{core,package}_throttles_total` | `/proc/cpuinfo`, `/sys/devices/system/cpu` | kHz × 1000 |
| `hwmon` | `node_hwmon_temp{,_max,_crit}_celsius`, `node_hwmon_temp_alarm`, `node_hwmon_temp_crit_alarm_celsius` (node_exporter-compatible: alarm × 0.001), `node_hwmon_fan{,_min}_rpm`, `node_hwmon_fan_{alarm,fault}`, `node_hwmon_in{,_min,_max}_volts`, `node_hwmon_in_alarm`, `node_hwmon_power{,_average}_watt`, `node_hwmon_chip_names`, `node_hwmon_sensor_label` | `/sys/class/hwmon` (coretemp, k10temp, nvme, drivetemp, nct67xx, …) | m°C ÷ 1000, mV ÷ 1000, µW ÷ 10⁶ |
| `edac` | `node_edac_{,csrow_}{correctable,uncorrectable}_errors_total` | `/sys/devices/system/edac/mc` | as-is |
| `zfs` | `node_zfs_arc_{size,c,c_min,c_max,hits,misses,…}`, `node_zfs_zpool_state` | `/proc/spl/kstat/zfs` | as-is |
| `smartctl` | `smartctl_device`, `_smart_status`, `_smartctl_exit_status`, `_temperature`, `_power_on_seconds`, `_power_cycle_count`, `_attribute`, `_error_log_count`, NVMe `_percentage_used`, `_available_spare{,_threshold}`, `_critical_warning`, `_media_errors`, `_num_err_log_entries`, `_unsafe_shutdowns`, `_bytes_{read,written}`, SAS `smartctl_scsi_grown_defect_list` | `smartctl --json`, every `--collector.smartctl.interval` (1h: each read wakes parked heads and restarts drive idle timers) | hours × 3600, NVMe data units × 512000 |
| `zpool` | `zfs_pool_{health,size_bytes,allocated_bytes,free_bytes,freeing_bytes,leaked_bytes,fragmentation_ratio,capacity_ratio,deduplication_ratio,readonly}`, `zfs_pool_vdev_{health,errors}`, `zfs_pool_data_errors`, `zfs_pool_scan_{in_progress,errors,end_timestamp_seconds}` | `zpool list -Hp`, `zpool status -p`, every `--collector.zpool.interval` (1m) | % ÷ 100 |

- `node_*` is scrape-compatible with node_exporter (Grafana dashboard 1860);
  `DCGM_FI_DEV_*` with dcgm-exporter (dashboard 12239). FB/VRAM fields are never exported.
  `smartctl_*` follows prometheus-community/smartctl_exporter, `zfs_pool_*` pdf/zfs_exporter
  (`smartctl_device` has fewer labels; `zfs_pool_vdev_*`/`zfs_pool_scan_*`/`zfs_pool_data_errors` are additions).
- Filters are Go-side prefix excludes (`--collector.filesystem.mountpoints-exclude`,
  `--collector.filesystem.fstypes-exclude`, `--collector.netdev.devices-exclude`,
  `--collector.disk.devices-exclude`, env `PME_*` equivalents). hwmon takes node_exporter-style regexes:
  `--collector.hwmon.chip-exclude` (chip label) and `--collector.hwmon.sensor-exclude` (matched against
  `chip;sensor`), for board sensor chips with unconnected inputs or unprogrammed limits, e.g.
  `'^platform_nct6775_\d+;(in[0-9]+|temp[37])$'` for a Nuvoton chip whose voltage limits were never set.
- A 256-entry per-family cap guards cardinality; families bounded by hardware (CPUs, sensors,
  drives, vdevs) cap at 8192. Drops bump `pme_series_dropped_total{family}`.
- `packaging/prometheus/probeme-alerts.yml` has early-warning rules: CPU/drive temperature,
  thermal throttling, fan/voltage alarms, ECC errors, SMART failing/pre-fail/reallocated sectors,
  SATA link CRC errors, NVMe and SATA SSD wear, NVMe spare/media errors, zpool health/vdev
  errors/scrub age/capacity, stale exporter.

## Design notes

- `internal/provider/cgo.go` is the only file that imports "C"; everything above sees plain Go structs. The libprobeme ABI (major 1) is frozen.
- Providers are `dlopen`ed at startup (`--providers=a.so,b.so`, else glob `${PME_PROVIDER_DIR:-/usr/local/lib}/libprobeme_*.so`); first provider to claim a capability wins.
- A 5s timer tick calls every provider into one C buffer (`--probe.timeout=3s`); ticks never overlap — a stalled call is abandoned and ticks skip until it returns. The result is copied into a Go snapshot and published via `atomic.Pointer` (latest wins).
- `/metrics` serves the last published snapshot as const metrics — no collect-on-scrape, no sample timestamps. `/-/ready` returns 503 until the first successful provider publish (host collectors don't count). The first tick runs at startup.
- The host reader runs in the same tick after the providers (cheap sysfs/procfs reads, `--path.procfs`/`--path.sysfs` for containers). smartctl and zpool run in their own pollers with per-command timeouts; a failed poll keeps the last good data and bumps `pme_provider_errors_total{provider="smartctl"|"zpool"}`. Drives in standby are not woken (`--nocheck=standby`); their last values are kept.
- On shutdown, providers are only destroyed/dlclosed once no `collect_all` is in flight.
- Exit codes: 0 clean, 1 config/startup error, 2 no provider with `--require-provider`.
- Unit conversions live only in `internal/metrics`; metric name strings only in `internal/metrics` and `internal/probe/selfmetrics.go`.

## Requirements

- Linux x86_64 (amd64) or aarch64, Go 1.23+, cgo toolchain, `pkg-config`; glibc ≥ 2.28 (RHEL 8+, Ubuntu 20.04+)
- `libprobeme` 1.0.0 with `struct pme_cpu.clk_tck` (renamed from `pad`; older headers fail to compile)
- `pkg-config --cflags --libs probeme` must succeed
- Optional: `smartmontools` ≥ 7.0 (JSON output) for `smartctl_*`; OpenZFS ≥ 0.8 userland for `zfs_pool_*`
- Optional, x86 servers: hwmon drivers for the sensors you want — `coretemp` (Intel) / `k10temp` (AMD)
  CPU temps are loaded automatically; `drivetemp` (SATA drive temps), `nct6775`/`it87` (board fans,
  voltages) and `ipmi_si` + `acpi_power_meter` (BMC power) may need `modprobe`/`/etc/modules-load.d`.
  EDAC needs the platform driver (`skx_edac`/`i10nm_edac` Intel, `amd64_edac` AMD) and ECC memory.

### Installing libprobeme

`probeme.pc` is generated at configure time, so set the prefix when configuring;
`cmake --install --prefix` alone leaves the wrong paths in it.

```
cd libprobeme
cmake --preset release -DCMAKE_INSTALL_PREFIX=/usr/local
cmake --build --preset release
sudo cmake --install build/release && sudo ldconfig
```

Providers land in `/usr/local/lib/libprobeme_{linux,nvml}.so`. For a user-local dev setup use
`-DCMAKE_INSTALL_PREFIX=$HOME/.local` and `export PKG_CONFIG_PATH=$HOME/.local/lib/pkgconfig LD_LIBRARY_PATH=$HOME/.local/lib`
(`test/fakeprovider/build.sh` defaults `PKG_CONFIG_PATH` to this).

## Quick start

```
make build          # builds the fake test provider too
./bin/probeme-mothership --providers=/usr/local/lib/libprobeme_linux.so
curl -s localhost:9167/metrics | head
```

## Install

`make install` always rebuilds, so stage it as your user and copy as root instead of
running `sudo make install` (root would need Go and `pkg-config probeme` on its PATH):

```
make install DESTDIR=$PWD/stage                    # stage/usr/local/{bin,lib/systemd/system}
sudo cp -r stage/usr/local/. /usr/local/
```

The shipped unit runs as `prometheus` and loads providers from `/usr/local/lib`. Create the
user; to change flags, override `ExecStart` (example below):

```
id prometheus >/dev/null 2>&1 || sudo useradd --system --no-create-home --shell /usr/sbin/nologin prometheus
sudo systemctl edit probeme-mothership           # paste the override below
sudo systemctl enable --now probeme-mothership
curl -s -o /dev/null -w '%{http_code}\n' localhost:9167/-/ready   # 200 once providers publish
```

```
[Service]
ExecStart=
ExecStart=/usr/local/bin/probeme-mothership \
	--provider.dir=/usr/local/lib \
	--probe.interval=5s \
	--probe.timeout=3s \
	--web.listen-address=127.0.0.1:9167
```

- Without a provider the service still starts, warns, and `/-/ready` stays 503; add
  `--require-provider` to fail instead.
- The unit listens on loopback only. For a remote Prometheus use `--web.listen-address=0.0.0.0:9167`
  and restrict the port with the host firewall (e.g. `ufw allow proto tcp from <prom-subnet> to any port 9167`).
- A provider whose init fails at startup (e.g. NVML before the GPU driver is ready) is skipped
  until the next restart.

### SMART and ZFS

`smartctl` and `zpool` are found on `PATH` (override with `--collector.smartctl.path`,
`--collector.zpool.path`); a missing binary disables that collector with one log line.

- zpool `list`/`status` run unprivileged where `/dev/zfs` is mode 0666 (OpenZFS packages on Debian/Ubuntu/RHEL default);
  otherwise the `zpool` poll fails and `pme_provider_errors_total{provider="zpool"}` rises.
- SMART needs raw device access, which the unprivileged `prometheus` user lacks. Opt in with the shipped
  drop-in (grants `CAP_SYS_RAWIO CAP_SYS_ADMIN CAP_DAC_OVERRIDE` as ambient capabilities to the exporter
  and its smartctl child; keep the listener on loopback or firewalled):

  ```
  sudo install -D -m 0644 packaging/probeme-mothership.service.d/smartctl.conf \
      /etc/systemd/system/probeme-mothership.service.d/smartctl.conf
  sudo systemctl daemon-reload && sudo systemctl restart probeme-mothership
  ```

  Without it, `smartctl_device_smartctl_exit_status` is 2 for every drive and the log shows "Permission denied".
- Drives behind a hardware RAID controller appear only if `smartctl --scan-open` lists them
  (e.g. `-d megaraid,N`); HBA/IT-mode and onboard SATA/NVMe always do.

Alert rules: copy `packaging/prometheus/probeme-alerts.yml` next to your Prometheus config and add it
to `rule_files`.

`sudo make uninstall` removes the binary and unit; the override lives in
`/etc/systemd/system/probeme-mothership.service.d/`.

## Development

```
make test           # go test -race ./... + CGO_ENABLED=0 build check
make integration    # boots the binary with the fake provider, promtool check
make run PROVIDERS=/usr/local/lib/libprobeme_linux.so
make docker-test ARCH=amd64   # libprobeme + make test integration in a linux/amd64 container (also ARCH=arm64)
```

`make docker-test` expects the libprobeme checkout at `../libprobeme` (`LIBPROBEME=` to override);
the non-native architecture runs under Docker's emulation.

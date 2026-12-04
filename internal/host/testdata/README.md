- `*.json`: real `smartctl --json` captures (NVMe, SATA via SAT, SAS/SCSI) copied verbatim from
  prometheus-community/smartctl_exporter `testdata/` (Apache-2.0).
- `zpool-status-raidz2-mirror.txt`: `LC_ALL=C zpool status -p` in the OpenZFS 2.3 format, with
  generic pool, device and date values.

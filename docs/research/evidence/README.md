# Evidence

Local copies of the primary sources used while reverse-engineering the pedal
(fetched 2026-12-06). Only MIT-licensed code is kept here; the archived vendor
binaries and their disassembly listings are **not** redistributed.

* `rgerganov-footswitch/` — `scythe.c`, `common.[ch]`, `scythe2.c`, README of
  <https://github.com/rgerganov/footswitch> (MIT, Radoslav Gerganov). The
  reference implementation for `0426:3011`.
* `LEAF241-scythe-footswitch/` — `docs/protocol.md`, `ScytheProtocol.cs`,
  `HidFeatureConnection.cs`, `HidNative.cs`, `KeyMap.cs` of
  <https://github.com/LEAF241/scythe-footswitch> (MIT), a .NET 8 Windows 11
  tool for the same device.

See [`../REVERSE-ENGINEERING.md`](../REVERSE-ENGINEERING.md) for how these were
used and what was verified on real hardware.

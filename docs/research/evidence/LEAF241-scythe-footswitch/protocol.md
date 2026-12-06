# Device and protocol notes

The supported device is the first-generation Scythe USB 2FOOT SWITCH:

- Vendor ID: `0426`
- Product ID: `3011`
- USB speed: Full-Speed
- Configuration interface: `MI_01`
- HID usage page: `FF00`
- HID usage: `0001`
- Feature report length: 8 bytes
- Feature report ID: `06`

The composite input interface (`MI_00`) exposes keyboard and mouse
top-level collections. The configuration utility deliberately opens only the
vendor-defined `MI_01` collection.

## Safety invariants

- Both left and right assignments must be present in every write transaction.
- A write is refused when only one pedal is supplied.
- The current configuration is read and backed up before every GUI write.
- F13–F24 and arbitrary raw usage IDs are not exposed because the original
  first-generation firmware is limited to a 101/102-key range.
- The device must be unplugged and reconnected after a successful write.

Protocol constants were adapted from the MIT-licensed
[`rgerganov/footswitch`](https://github.com/rgerganov/footswitch) project.

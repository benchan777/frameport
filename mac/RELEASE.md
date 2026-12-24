- **Settings → Advanced → Wi-Fi deletion support → Test invalid handle…** compares a real gallery photo’s metadata with the fixed test handle. The report identifies which read returned Device Busy (0x2019).
- Busy GetObjectInfo reads allow two more attempts after 0.5 and 1.5 seconds. Each attempt refreshes the gallery list and verifies the same control photo. Only an explicit InvalidObjectHandle (0x2009) for the test handle after a successful control read permits the active command.
- Use a spare card with disposable photos only. Unexpected camera behavior could cause data loss. DeleteObject is limited to the fixed test handle, once per connection, with confirmation and no retries. Check support remains read-only.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

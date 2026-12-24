- Settings → Advanced → Wi-Fi deletion support now offers a separate **Test invalid handle…** diagnostic. **Check support** remains read-only.
- Use a spare card with only disposable photos. Unexpected camera behavior could cause data loss. Confirming the test authorizes one real DeleteObject request for a fixed test handle, independent of your selection.
- Frameport checks the cached and fresh gallery lists and requires GetObjectInfo to return InvalidObjectHandle before sending the command. No automatic retries. Copy the report to review the response. A rejected handle cannot establish permission to delete actual photos.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

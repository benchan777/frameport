Temporary read-only Wi-Fi diagnostic for the X-E5.

Open the connected gallery, then choose Settings → Advanced → Wi-Fi deletion support → Check support. Use Copy to share the result. Recording diagnostics is optional.

The check requests GetDeviceInfo (0x1001) once and looks for DeleteObject (0x100B) in the returned operations list. It never sends a deletion request. A listing does not establish permission to delete, and a missing listing does not rule out other protocols.

Requires Apple silicon and macOS 26 or later. Cross-compiled and ad hoc signed without Apple notarization. Native runtime and camera checks are pending.

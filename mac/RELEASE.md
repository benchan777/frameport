Mac 0.50.10 for Apple silicon and macOS Tahoe 26 or later.

- Reuse verified thumbnail metadata during the current gallery session. Refresh and reconnect verify it again.
- Pass image bytes directly to Swift and update individual gallery tiles as previews arrive.
- Reduce cache timestamp writes and repeated storage scans.
- Pause thumbnail loading and signal monitoring when the window is hidden, minimized or fully covered. Imports continue with less frequent progress updates.
- Calculate batch time remaining from running totals.

This prerelease is ad hoc signed and has no Apple notarization.

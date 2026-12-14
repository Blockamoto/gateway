Gateway Table Preview for Linux and macOS

This development preview includes 171 public Bitcoin blocks. It starts with
network peers, serving and automatic application updates disabled. Your browser
opens a local page. Closing a browser tab
does not stop Gateway. Quit gateway-client in your system process monitor
before removing or replacing it.

Linux portable
Extract the entire tar.gz into a new writable directory and run ./gateway-client
from it. Keep portable.marker and sample.zip beside the executable. Your
blocks-on-demand-data folder stays in the extracted directory.

Linux installer
Open the matching .deb with your software installer. Start Gateway Table
Preview from the applications menu. Data stays in the gateway-table-preview
folder under XDG_DATA_HOME (normally ~/.local/share).

Mac
Extract the ZIP. Open Gateway Table Preview.app in place, or run the included
Install Gateway Table.command from the installer ZIP to copy the app into
your Applications folder. Quit and move any previous preview aside first.
Both use ~/Library/Application Support/Gateway Table Preview for data.
This test build is not notarized. If macOS blocks it, wait for a signed build.

Open Table and choose Index > Bitcoin data > All fields. Save heights 0 to
170. Find the following output from block 9, spent in block 170.
0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9:0

Removing the installed program leaves your data in place. Back it up before
changing versions. Never point a preview at an existing Gateway profile.

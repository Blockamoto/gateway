# Gateway RC8 update checklist

The source of record for a Windows RC8 update is the GitHub branch `codex/gateway-080-rc8` in `Blockamoto/gateway`. Keep the last working version in its history. Never include profiles, private workbooks, downloaded blocks, machine settings or signing credentials.

1. Fetch the branch. Check for newer work and integrate it before changing the shared branch. Use a clean source snapshot and record its Git tree ID. Build from that exact snapshot. Run the targeted tests and audit all installer payloads.
2. Commit the tested source and advance the branch with a fast-forward update. Fetch the remote again. Run `python scripts/verify-rc8-source.py TREE_ID` in a checkout with that Git remote. Stop deployment on a mismatch. Record the returned GitHub commit and the SHA-256 of the tested executable in the package report.
3. Test the portable update and rollback on an isolated profile. Verify the existing application files and save a rollback copy. Close the verified target process cleanly. Replace only the packaged application files and leave the profile in place.
4. Check the installed executable against the tested SHA-256. Reopen the same Gateway profile and confirm its address, saved coverage and intended run state. Keep a deliberate pause or stop unless the user has requested a restart.

This check covers source identity. Separately verify the package hashes and the client that is running on the machine.

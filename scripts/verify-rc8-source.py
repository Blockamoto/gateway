"""Require the GitHub RC8 head to match the Git tree used by the build."""
import argparse
import re
import subprocess

BRANCH = "refs/heads/codex/gateway-080-rc8"
REMOTE = "https://github.com/Blockamoto/gateway.git"


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tree", help="40-character Git tree ID of the tested source")
    expected = parser.parse_args().tree
    if not re.fullmatch(r"[0-9a-f]{40}", expected) or git("cat-file", "-t", expected) != "tree":
        parser.error("Expected the Git tree ID of the source snapshot")
    commit = git("ls-remote", "--exit-code", REMOTE, BRANCH).split()[0]
    git("fetch", "--no-tags", "--no-write-fetch-head", REMOTE, BRANCH)
    tree = git("rev-parse", "--verify", commit + "^{tree}")
    if tree != expected or git("ls-remote", "--exit-code", REMOTE, BRANCH).split()[0] != commit:
        raise SystemExit("GitHub RC8 changed or differs from the tested source. Check before deploying.")
    print("GitHub RC8 verified", commit, tree)


if __name__ == "__main__":
    main()

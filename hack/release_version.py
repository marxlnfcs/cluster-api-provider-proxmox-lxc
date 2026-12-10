"""Validate a v-prefixed SemVer tag that can also be used as an OCI tag."""

import re
import sys

NUMBER = r"(?:0|[1-9][0-9]*)"
IDENTIFIER = rf"(?:{NUMBER}|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
VERSION = re.compile(
    rf"v({NUMBER})\.({NUMBER})\.({NUMBER})(?:-({IDENTIFIER}(?:\.{IDENTIFIER})*))?",
    re.ASCII,
)


def parse_version(tag):
    match = VERSION.fullmatch(tag)
    if not match or len(tag) > 128:
        raise ValueError(f"{tag!r} must be a v-prefixed SemVer OCI tag without build metadata")
    major, minor, patch, prerelease = match.groups()
    return int(major), int(minor), int(patch), prerelease


if __name__ == "__main__":
    try:
        parse_version(sys.argv[1])
    except (IndexError, ValueError) as error:
        sys.exit(str(error))

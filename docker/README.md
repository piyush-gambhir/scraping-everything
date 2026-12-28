`seccomp.json` is Docker's default seccomp profile (Apache-2.0, from
[moby/profiles](https://github.com/moby/profiles/blob/main/seccomp/default.json)) with one rule added at the
end. The rule allows `clone`, `unshare` and `chroot` without extra capabilities, which Chromium needs to
build its own sandbox. See [SECURITY.md](../SECURITY.md).

---
title: "The ksef.conf file and environment variables"
description: "The ~/.config/ksef.conf file in key=value format: env, nip, ksef_token, cache_dir and convert_options. KSEF_CONFIG and KSEF_TOKEN variables, what goes to disk."
---

# Configuration

The file `$XDG_CONFIG_HOME/ksef.conf`, in `key=value` format; when
`XDG_CONFIG_HOME` is unset, `~/.config/ksef.conf`. The `KSEF_CONFIG` variable
points to a different path. A `KSEF_CONFIG` that names a missing file is an
error; a missing file at the default path is not. Public keys are cached in
`$XDG_CACHE_HOME/ksef`, or `~/.cache/ksef` when that is unset. These paths are
the same on every system.

```
env=test            # test | demo | prod
nip=1234563218      # the NIP the program logs in as
ksef_token=         # leave empty and set KSEF_TOKEN
# cache_dir=~/.cache/ksef
```

| Key               | Meaning                                                        |
|-------------------|----------------------------------------------------------------|
| `env`             | Environment. Defaults to `test`.                               |
| `nip`             | Your NIP, the one the program logs in as. `list`, `pull`,      |
|                   | `status` and `selfcheck` need it and the token. When unset,    |
|                   | `send` uses the invoice's seller NIP.                          |
| `ksef_token`      | KSeF token. A non-empty `KSEF_TOKEN` takes precedence; an empty one does not override the file. |
| `cache_dir`       | Directory for KSeF's public keys, an absolute path or one starting with `~/`. Defaults to `$XDG_CACHE_HOME/ksef`, else `~/.cache/ksef`. |
| `convert_options` | Options that `ksef convert` always starts with.                |

## Errors in the file

The program refuses a file it does not understand, so that a mistyped line
does not leave the default `env=test` while the invoice was meant for
production. The error names the file and the line number, and never the value
of the line.

- A key not in the table above, including `ENV` or `nipp`, is an error that
  lists the keys that exist. The file is strict: unknown keys are never
  skipped.
- A line that is not `key=value` is an error with its number only.
- A key set twice is an error that names the key and the line of the first one.
- A value that opens a quote and never closes it is an error with the number
  and the key. So is text after a closing quote (`nip="1234563218" x`); only a
  comment may follow.
- An `env` other than `test`, `demo` or `prod`, and an empty `env`, is an error
  with the line number and the allowed values, without the value that was
  written.
- A `nip` that is not 10 digits is an error. An empty `nip` is fine.
- A `cache_dir` that is neither an absolute path nor `~` or `~/...` is an
  error.
- A byte-order mark at the start of the file is ignored.
- A ` #` starts a comment, except inside quotes: `--place "Nowy #1"` stays whole.

```
Error: /home/jan/.config/ksef.conf: line 2: unknown key "nipp" - the keys are env, nip, ksef_token, cache_dir, convert_options - remove or fix the line; ksef.conf does not accept unknown keys
Error: /home/jan/.config/ksef.conf: line 2: not a key=value line
Error: /home/jan/.config/ksef.conf: line 3: nip is set twice (first on line 2)
Error: /home/jan/.config/ksef.conf: line 2: convert_options: the value opens a quote and never closes it
Error: /home/jan/.config/ksef.conf: line 2: nip must be 10 digits
```

Upgrading: a file that an older version accepted may be refused now (an
unknown key, a key set twice, a `nip` that is not 10 digits). The message names
the line. Fix or remove that line; nothing else needs to change.

`convert_options` in the file is read as a command line. See
[Invoices from Invoify](invoify.md) for what it may hold: `--send`, `--yes` and
`-y` are refused there, and the command line wins over the rest.

## File permissions

A file with a token should be readable by its owner only: `chmod 600
~/.config/ksef.conf`. `ksef init` creates it that way. When the file holds a
non-empty `ksef_token` and the group or others have any permission on it,
every command prints a warning on stderr and goes on. The warning does not
apply on Windows.

```
[ WARN ] /home/jan/.config/ksef.conf holds ksef_token and is accessible to other users - run: chmod 600 /home/jan/.config/ksef.conf
```

`ksef config` prints the settings in force, for other programs; see
[Commands](commands.md).

Only KSeF's public keys are written to disk, refreshed once a day. Every
command logs in from scratch.

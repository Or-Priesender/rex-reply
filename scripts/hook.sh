#!/bin/sh
# Runs `rex-reply hook`. Does nothing outside Rex, or when the binary is not installed,
# so the plugin never shows hook errors.
[ -n "$REX_BLOCK" ] || exit 0

bin="$REX_REPLY_BIN"
if [ -z "$bin" ]; then
  bin=$(command -v rex-reply 2>/dev/null)
fi
if [ -z "$bin" ]; then
  for p in /opt/homebrew/bin/rex-reply /usr/local/bin/rex-reply "$HOME/go/bin/rex-reply" "$HOME/.local/bin/rex-reply"; do
    [ -x "$p" ] && bin=$p && break
  done
fi
[ -n "$bin" ] || exit 0
exec "$bin" hook

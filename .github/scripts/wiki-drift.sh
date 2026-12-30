#!/usr/bin/env bash
# Compares the wiki as it is now with the wiki the docs would publish.
#   usage: wiki-drift.sh EXPECTED_DIR WIKI_DIR
# Exit 0: identical. Exit 1: hand edits found (a summary and diff go to stdout).
set -u
expected=${1:?expected dir}
wiki=${2:?wiki dir}

if diff -rq --strip-trailing-cr -x .git "$expected" "$wiki" >/dev/null; then
  exit 0
fi

echo "Files that differ from what docs/ would publish:"
echo
diff -rq --strip-trailing-cr -x .git "$expected" "$wiki" \
  | sed -E "s#^Only in $expected: (.*)#- missing from the wiki: \1#; \
            s#^Only in $wiki: (.*)#- added by hand: \1#; \
            s#^Files .* and $wiki/(.*) differ#- edited by hand: \1#"
echo
echo "Diff (expected, then actual), first 80 lines:"
echo
echo '```diff'
diff -ru --strip-trailing-cr -x .git "$expected" "$wiki" | head -80
echo '```'
exit 1

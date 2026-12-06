# Lists every SQL statement in the Go code whose query plan scans a whole
# table or sorts in a temporary b-tree. Run from the repo root:
#   sqlite3 /tmp/plan.db < internal/database/schema.sql
#   python3 docs/perf/data/db-indexes-2026-12-06/plan-scan.py /tmp/plan.db
import glob, re, subprocess, sys

db = sys.argv[1]
hits = []
for f in glob.glob('internal/**/*.go', recursive=True) + glob.glob('cmd/**/*.go', recursive=True):
    if f.endswith('_test.go'):
        continue
    src = open(f).read()
    for m in re.finditer(r'`([^`]*)`', src):
        q = m.group(1).strip()
        if not re.match(r'(?is)^(with|select|update|delete|insert)\b', q):
            continue
        q = q.replace('%s', '?').replace('%d', '1')
        line = src[:m.start()].count('\n') + 1
        r = subprocess.run(['sqlite3', db, 'EXPLAIN QUERY PLAN ' + q], capture_output=True, text=True)
        plan = (r.stdout + r.stderr).strip()
        scans = [l for l in plan.splitlines() if re.search(r'SCAN (?!CONSTANT)', l) or 'TEMP B-TREE' in l]
        if scans:
            hits.append(f"{f}:{line}\n  {' '.join(q.split())[:160]}\n  " + "\n  ".join(scans))
print(len(hits))
print("\n".join(hits))

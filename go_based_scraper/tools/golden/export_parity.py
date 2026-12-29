"""Export golden {in, out} files from the real Python scraper functions.

Usage (from the repo root):
    python3 go_based_scraper/tools/golden/export_parity.py

Writes go_based_scraper/testdata/golden/<function>.json as
[{"in": ..., "out": ...}, ...]. The Go differential tests load these and assert
equality, so any drift between the two implementations fails the build.

Python is used only as a migration oracle here: when Python is retired the
golden files stay as regression tests.
"""

import json
import os
import sys
from datetime import datetime

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
if REPO_ROOT not in sys.path:
    sys.path.insert(0, REPO_ROOT)
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import corpus  # noqa: E402

from scraper.dedup import edition as ed  # noqa: E402
from scraper.dedup import title as ti  # noqa: E402
from scraper.dedup import url as du  # noqa: E402
from scraper.patterns import classify_link, years_in  # noqa: E402
from scraper.patterns import is_blocked_host, is_html_url, is_conference_hostname  # noqa: E402
from scraper.schema import date_parsing as dp  # noqa: E402
from scraper.schema.normalize import normalize_extraction  # noqa: E402

OUT_DIR = os.path.join(REPO_ROOT, "go_based_scraper", "testdata", "golden")
NOW = datetime.fromisoformat(corpus.NOW)


def _dump(name, cases):
    os.makedirs(OUT_DIR, exist_ok=True)
    path = os.path.join(OUT_DIR, f"{name}.json")
    with open(path, "w", encoding="utf-8") as fh:
        json.dump(cases, fh, indent=1, sort_keys=True, default=str)
    print(f"  {name}: {len(cases)} cases -> {os.path.relpath(path, REPO_ROOT)}")


def export_canonical_url():
    return [{"in": u, "out": du.canonical_url(u)} for u in corpus.URLS]


def export_title_key():
    return [
        {"in": t, "out": ti.title_key(t), "acronym": ti.acronym_from_title(t)}
        for t in corpus.TITLES
    ]


def export_years_in():
    return [{"in": t, "out": years_in(t)} for t in corpus.YEAR_TEXTS]


def export_classify_link():
    """classify_link takes a clock; pin it so the year window is stable."""
    out = []
    for u in corpus.URLS:
        accepted, reason = classify_link(u, now=NOW)
        out.append({"in": u, "accepted": accepted, "reason": reason})
    return out


def export_hostname():
    hosts = sorted({u.split("/")[2].lower() for u in corpus.URLS if "://" in u})
    return [
        {"in": h, "out": is_conference_hostname(h, now=NOW)} for h in hosts if h
    ]


def export_url_predicates():
    out = []
    for u in corpus.URLS:
        host = u.split("/")[2].lower() if "://" in u else ""
        out.append({
            "in": u,
            "html": is_html_url(u),
            "blocked": is_blocked_host(host),
        })
    return out


def export_edition():
    """Edition identity: the deadline/year priority chain."""
    out = []
    for t, ds, site, dls in corpus.EDITION_CASES:
        deadlines = [dp.coerce_date(d) for d in dls]
        out.append({
            "in": {"title": t, "date_start": ds, "website": site, "deadlines": dls},
            "year": ed.edition_year(t, ds, site, deadlines),
            "key": ed.edition_key(t, ds, site, deadlines),
        })
    return out


def export_coerce_date():
    """coerce_date returns a date or None; render None explicitly."""
    out = []
    for v in corpus.DATES:
        d = dp.coerce_date(v)
        out.append({"in": v, "out": d.isoformat() if d is not None else None})
    return out


def export_sanitize_dates():
    """normalize_extraction: every date rule, applied to raw LLM output."""
    fields = ("date_start", "date_end", "abstract_deadline", "full_paper_deadline")
    out = []
    for raw in corpus.SANITIZE_CASES:
        result = normalize_extraction(raw, NOW.date())
        out.append({
            "in": raw,
            "out": {f: result[f] for f in fields},
            "notes": result["sanitize_notes"],
        })
    return out


def main():
    exporters = [
        export_canonical_url,
        export_title_key,
        export_years_in,
        export_classify_link,
        export_hostname,
        export_url_predicates,
        export_edition,
        export_coerce_date,
        export_sanitize_dates,
    ]
    print(f"exporting golden files to {os.path.relpath(OUT_DIR, REPO_ROOT)}")
    for fn in exporters:
        _dump(fn.__name__.replace("export_", ""), fn())
    print("done")


if __name__ == "__main__":
    main()
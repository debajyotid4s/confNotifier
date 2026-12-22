"""Input corpus for the Go parity golden files.

Inputs are real-world shaped: every URL in config/sources.json plus the
hand-written edge cases that the Python test suite covers (tracking params,
index files, TBA records, stale editions, odd date strings). Keeping the corpus
in one place means the exporter and any future re-run agree on the inputs.
"""

# A fixed clock so year-window logic is deterministic across runs.
NOW = "2026-12-22T00:00:00"

URLS = [
    # --- canonicalisation edge cases -------------------------------------
    "https://www.example.edu/cfp",
    "http://WWW.Example.Edu/cfp/",
    "https://example.edu/cfp/index.html",
    "https://example.edu/cfp/default.asp",
    "https://example.edu/cfp#abstract",
    "https://example.edu/cfp?utm_source=newsletter&fbclid=abc",
    "https://example.edu/cfp?phpsessid=xyz&page=2",
    "https://example.edu:443/cfp",
    "https://example.edu//cfp///deadline",
    "https://example.edu/home",
    "https://example.edu/en",
    "https://example.edu/bn",
    "not a url",
    "",
    "ftp://example.edu/cfp",
    "https://example.edu/",
    "https://sub.dom.example.ac.bd/cfp2026",
    # --- conference-ish URLs (should classify True) ----------------------
    "https://icuist.org/cfp",
    "https://www.itcct.org/2026/call-for-papers",
    "https://iccit.org.bd/cfp",
    "https://qpain.org/cfp2027",
    "https://peeiacon.org/call-for-papers",
    "https://cse.buet.ac.bd/nccesd2026/cfp",
    "https://www.example.edu/workshop-cfp",
    "https://example.edu/icece2026/submission",
    "https://spicscon.org/call-for-paper",
    "https://example.edu/event/icable2026",
    # --- non-conference URLs (should classify False) ---------------------
    "https://facebook.com/groups/conference",
    "https://example.edu/cfp.pdf",
    "https://example.edu/image.jpg",
    "https://twitter.com/i/flow/login",
    "https://example.edu/research",
    "https://example.edu/faculty",
    "https://example.edu/campus-map",
    "https://mail.example.edu/inbox",
    "https://example.edu/library",
    # --- stale editions ---------------------------------------------------
    "https://example.edu/icece2019/cfp",
    "https://example.edu/nccesd2015/call-for-papers",
    "https://example.edu/old-conference-2011/cfp",
    # --- junk / infra hosts ----------------------------------------------
    "https://library.example.edu/dspace",
    "https://ir.example.edu/handle/123/45",
    "https://example.edu/wp-content/uploads/x",
    # --- root_year legacy tag (retired source type, still parsed) --------
    "root_year:2026:https://example.edu/cfp",
]

TITLES = [
    "International Conference on Computer and Information Technology",
    "ICCIT 2026 – 29th International Conference on Computer and Information Technology",
    "ICECE 2026",
    "8th International Conference on Chemical Engineering (ICChE 2026)",
    "QPAIN 2027 | International Conference on Quantum Photonics",
    "IEEE International Conference on Biomedical Engineering",
    "",
    "   ",
    "TBA",
    " upcoming conference ",
    "Workshop on Deep Learning 2026",
    "the 5th International Conference on Everything",
]

# (title, date_start, website, deadlines) tuples for edition identity.
EDITION_CASES = [
    ("ICCIT 2026", "2026-12-10", "https://iccit.org.bd", []),
    ("ICCIT 2026", None, "https://iccit.org.bd", ["2026-08-01"]),
    ("International Conference on Computer and Information Technology",
     None, "https://iccit.org.bd", ["2026-08-01"]),
    ("Some Conference", None, "https://conf.org/2027", []),
    ("Some Conference", None, None, []),
    ("Some Conference", "TBA", None, []),
    ("Some Conference", "not-a-date", None, []),
    ("Conference X 2026", None, None, ["garbage", "2026-01-05"]),
    ("", "2026-01-01", "https://x.org", []),
    ("ICECE 2026", "2026-12-10", "https://icece.org.bd", ["2026-06-30", "2026-09-15"]),
]

DATES = [
    "2026-12-10",
    "10 December 2026",
    "December 10, 2026",
    "Dec 10, 2026",
    "2026/12/10",
    "10-12-2026",
    "12/10/2026",
    "2026-12",
    "December 2026",
    "TBA",
    "To be announced",
    "",
    None,
    "10th December 2026",
    "Jan 5-7, 2027",
    "5 January 2027 - 7 January 2027",
    "2026-13-45",
    "not a date at all",
    1767225600,
    "2026.12.10",
]

YEAR_TEXTS = [
    "Conference 2026",
    "no year here",
    "2026 and 2027",
    "ICECE 2019",
    "1999",
    "",
    "the year two thousand",
    "20262027",
]
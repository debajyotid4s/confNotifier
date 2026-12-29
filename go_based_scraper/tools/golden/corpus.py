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

def _sanitize_case(abstract=None, full_paper=None, start=None, end=None):
    """Raw LLM-shaped extraction; each deadline is (date, context) or None."""
    def deadline(value):
        return None if value is None else {"date": value[0], "context": value[1]}
    return {
        "date_start": start,
        "date_end": end,
        "abstract_deadline": deadline(abstract),
        "full_paper_deadline": deadline(full_paper),
    }


# Raw extractions for normalize_extraction (clock: NOW).
SANITIZE_CASES = [
    # Future deadlines survive: near, far and due today.
    _sanitize_case(("2026-12-30", "Abstract Submission: December 30, 2026"),
                   ("2027-02-12", "Full paper submission deadline"), "2027-05-01", "2027-05-03"),
    _sanitize_case(("2026-12-22", None)),
    _sanitize_case(("2027-11-30", None), None, "2028-01-10"),
    # Past deadlines are kept here; validation judges them.
    _sanitize_case(("2026-10-01", None), ("2026-11-01", None), "2027-01-10"),
    # Extensions: the latest date in the evidence wins.
    _sanitize_case(None, ("2027-01-10", "Full paper: January 10, 2027 January 31, 2027"), "2027-04-01"),
    _sanitize_case(("2027-01-31", "10 January 2027, extended to 31 January 2027")),
    _sanitize_case((None, "Abstract deadline: 15/01/2027")),
    _sanitize_case(("2027-01-15", "January 15 extended to February 5, 2027")),
    _sanitize_case(("2027-01-15", "Jan 15 or Feb 5, 2027; Dec 1, 2026")),
    _sanitize_case(("2027-01-15", "January 15, 2027\u00a0\u2192\u00a0February\u00a05,\u00a02027")),
    _sanitize_case(("2027-01-15", "Copyright 01/01/2099 and 2019-01-01")),
    _sanitize_case(("2027-01-15", "2027-02-30 then 25/01/2027 then 01/28/2027")),
    # An extension past the conference end is dropped.
    _sanitize_case(("2027-01-15", "January 15, 2027; June 1, 2027"), None, "2027-03-01"),
    # Implausible, placeholder and unparseable values.
    _sanitize_case(("2024-01-15", None), ("2031-01-15", None), "2040-01-01"),
    _sanitize_case(("2025-01-15", None), ("2030-12-31", None)),
    _sanitize_case(("TBA", None), ("soon", None), "To be announced", "garbage"),
    _sanitize_case((None, None), (None, None)),
    _sanitize_case(("", ""), None, ""),
    # Conference range and ordering.
    _sanitize_case(None, ("2027-03-02", None), "2027-03-01", "2027-03-03"),
    _sanitize_case(None, ("2027-03-04", None), "2027-03-01", "2027-03-03"),
    _sanitize_case(None, ("2027-03-04", None), "2027-03-05", "2027-03-01"),
    _sanitize_case(("2027-02-10", None), ("2027-01-10", None), "2027-05-01"),
    _sanitize_case(("15 January 2027", None), None, "March 1, 2027", "2027-03-02T00:00:00Z"),
]

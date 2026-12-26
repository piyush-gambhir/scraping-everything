"""TokenCompressor.compress must give the same text as one regex pass per rule, in linear time."""

import random
import re
import sys

import pytest

import utils.compression as compression
from utils.compression import TokenCompressor

ALL_CHARACTERS = [chr(c) for c in range(sys.maxunicode + 1) if not 0xD800 <= c < 0xE000]

# The passes compress() used to run, in order. Frozen here on purpose.
OLD_PASSES = [
    (r"\s+", " ", 0),
    (r"\n\s*\n", "\n", 0),
    (r"<!--.*?-->", "", 0),
    (r"<script[^>]*>.*?</script>", "", re.DOTALL),
    (r"<style[^>]*>.*?</style>", "", re.DOTALL),
    (r"<noscript[^>]*>.*?</noscript>", "", re.DOTALL),
    (r"&nbsp;", " ", 0),
    (r"&amp;", "&", 0),
    (r"&lt;", "<", 0),
    (r"&gt;", ">", 0),
    (r"&quot;", '"', 0),
    (r"&#39;", "'", 0),
]


def compress_with_one_pass_per_rule(text, aggressive=False):
    """The original implementation: every rule is its own re.sub, in order."""
    compressor = TokenCompressor()
    for pattern, replacement, flags in OLD_PASSES:
        text = re.sub(pattern, replacement, text, flags=flags)
    for term, abbreviation in compressor.html_mappings.items():
        text = re.sub(rf"\b{re.escape(term)}\b", abbreviation, text, flags=re.IGNORECASE)
    for term, abbreviation in compressor.schema_mappings.items():
        text = re.sub(rf"\b{re.escape(term)}\b", abbreviation, text)
    if aggressive:
        text = compressor._aggressive_compression(text)
    return text.strip()


@pytest.mark.parametrize(
    ("text", "expected"),
    [
        ("  The\n\n title \t of\u00a0a  Class ", "The t of a cls"),
        ("a<!-- x\ny -->b<!--> c -->d<!-- open", "abd<!-- open"),
        ("a<script src='x'>1</script>b<script>2", "ab<script>2"),
        ("<style <style>x</style>y</style>", "y</sty>"),
        ("<script <script </script>", "<script <script </script>"),
        ("<SCRIPT>x</SCRIPT>", "<SCRIPT>x</SCRIPT>"),
        ("&amp;lt;script&amp;gt; &lt;script&gt;x&lt;/script&gt;", "<script> <script>x</script>"),
        ("TITLE className classname Type type", "t cN cN Type typ"),
        ("data-src data- data-é aria-label=x xdata-y", "d-s data- d-é ar-label=x xdata-y"),
        ("title_ étitle title-é", "title_ étitle t-é"),
        ("cla\u017fs javascr\u0131pt javascr\u0130pt \u017ftring", "cls js js \u017ftring"),
    ],
)
def test_known_outputs(text, expected):
    assert TokenCompressor().compress(text) == expected
    assert compress_with_one_pass_per_rule(text) == expected


def test_matches_one_pass_per_rule_on_random_text():
    compressor = TokenCompressor()
    pieces = [
        "<script", "<script>", "</script>", "<style a=1>", "</style>", "<noscript>",
        "</noscript>", "<!--", "-->", "<!-->", "--", ">", "<", "&nbsp;", "&amp;",
        "&amp;lt;", "&lt;script&gt;", "&quot;", "&#39;", "\n\n", "\x1c", "\u2028", "é", "_",
        "\u017f", "\u0130", "\u0131", "\u212a", "please", "make sure", "structured data",
        *compressor.html_mappings, *compressor.schema_mappings,
        *compressor.html_mappings.values(), *compressor.schema_mappings.values(),
    ]  # fmt: skip
    rng = random.Random(10)
    for i in range(1500):
        text = "".join(
            rng.choice((str, str, str.upper, str.title))(rng.choice(pieces))
            + rng.choice(("", " ", " ", "-", ".", ": "))
            for _ in range(rng.randint(0, 40))
        )
        aggressive = i % 4 == 0
        assert compressor.compress(text, aggressive) == compress_with_one_pass_per_rule(
            text, aggressive
        ), repr(text)


def test_content_patterns_still_describe_the_passes():
    patterns = TokenCompressor().content_patterns
    assert [(p, r, f[0] if f else 0) for p, r, *f in patterns] == OLD_PASSES


def test_character_classes_match_the_regex_engine():
    """split() and the case lookup must know every character that \\s and IGNORECASE know."""
    everything = "".join(ALL_CHARACTERS)
    assert re.findall(r"\s", everything) == [c for c in ALL_CHARACTERS if not c.split()]

    compressor = TokenCompressor()
    for letter in sorted(set("".join(compressor.html_mappings).lower()) - {"-"}):
        for variant in re.findall(letter, everything, flags=re.IGNORECASE):
            for term, abbreviation in compressor.html_mappings.items():
                word = term.lower().replace(letter, variant) + "x" * term.endswith("-")
                assert compressor.compress(word) == abbreviation + "x" * term.endswith("-")


def test_one_term_pass_is_enough():
    """No abbreviation may be a term, or a second pass would change the text again."""
    compressor = TokenCompressor()
    for mapping in (compressor.html_mappings, compressor.schema_mappings):
        for abbreviation in mapping.values():
            assert compressor.compress(f"{abbreviation} {abbreviation}x") == (
                f"{abbreviation} {abbreviation}x"
            )


@pytest.mark.parametrize("opener", ["<!-- ", "<script> ", "<script ", "<style> ", "<noscript> "])
def test_openers_without_closer_are_searched_once(opener):
    """Counts find() calls: the regexes read the rest of the text once per opener."""

    class CountingText(str):
        calls = 0

        def find(self, *args):
            CountingText.calls += 1
            return super().find(*args)

    text = CountingText(opener * 10_000)
    is_tag = opener != "<!-- "
    name = opener.strip(" <>")
    closer = f"</{name}>" if is_tag else "-->"
    result = compression._remove_spans(text, opener.rstrip(" >"), closer, tag=is_tag)

    assert result == text
    assert CountingText.calls <= 3
    # About 400,000 characters, the most the engine sends. Minutes with the regexes.
    large = opener * (400_000 // len(opener))
    assert TokenCompressor().compress(large).count("<") == large.count("<")

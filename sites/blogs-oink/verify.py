"""Check rendered assets and canonical articles before publishing the Pages bundle."""

import argparse
import json
import re
from xml.etree import ElementTree
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

CANONICAL_HOST = "xworktech.com"
ORGANIZATION_ID = "https://xworktech.com#organization"
COLUMNS = (
    "00-global", "01-id-security", "02-iac-devops", "03-observability",
    "04-infra-platform", "05-data-ai", "06-workshops",
)


class Page(HTMLParser):
    def __init__(self, source):
        super().__init__(convert_charrefs=True)
        self.links = []
        self.assets = []
        self.canonical = None
        self.translations = set()
        self.template = None
        self.template_options = set()
        self.title = ""
        self.description = None
        self.og = {}
        self.jsonld = []
        self._in_title = False
        self._in_jsonld = False
        self._title_parts = []
        self._jsonld_parts = []
        self.feed(source)

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "title":
            self._in_title = True
            self._title_parts = []
        if tag == "script" and (attrs.get("type") or "").lower() == "application/ld+json":
            self._in_jsonld = True
            self._jsonld_parts = []
        if tag == "meta":
            name = (attrs.get("name") or "").lower()
            prop = (attrs.get("property") or "").lower()
            content = attrs.get("content")
            if name == "description" and content is not None:
                self.description = content
            if prop.startswith("og:") and content is not None:
                self.og[prop] = content
        if attrs.get("data-blog-template"):
            self.template = attrs["data-blog-template"]
        if tag == "template" and attrs.get("data-blog-layout-option"):
            self.template_options.add(attrs["data-blog-layout-option"])
        if tag == "link" and attrs.get("href"):
            href = attrs["href"]
            if attrs.get("rel") == "canonical":
                self.canonical = href
            elif attrs.get("rel") == "alternate" and attrs.get("hreflang"):
                self.translations.add(href)
            elif attrs.get("rel") in {"stylesheet", "icon", "preload", "modulepreload", "apple-touch-icon"}:
                self.assets.append(href)
            else:
                self.links.append(href)
        if tag == "a" and attrs.get("href"):
            self.links.append(attrs["href"])
        if tag in {"img", "script", "video", "audio", "source"} and attrs.get("src"):
            self.assets.append(attrs["src"])
        for name, value in attrs.items():
            if value and name in {"data-offline-search-index-json-src", "data-offline-search-body-json-src"}:
                self.assets.append(value)

    def handle_data(self, data):
        if self._in_title:
            self._title_parts.append(data)
        if self._in_jsonld:
            self._jsonld_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "title" and self._in_title:
            self.title = "".join(self._title_parts).strip()
            self._in_title = False
        if tag == "script" and self._in_jsonld:
            raw = "".join(self._jsonld_parts).strip()
            if raw:
                self.jsonld.append(json.loads(raw))
            self._in_jsonld = False


def graph_nodes(jsonld_blocks):
    nodes = []
    for block in jsonld_blocks:
        if isinstance(block, dict) and isinstance(block.get("@graph"), list):
            nodes.extend(item for item in block["@graph"] if isinstance(item, dict))
        elif isinstance(block, dict):
            nodes.append(block)
    return nodes


def verify(root, report, template):
    def path_for(route):
        return root / unquote(route.lstrip("/"))

    def require(file):
        if not file.is_file() or not file.stat().st_size:
            raise SystemExit(f"Missing or empty: {file}")
        return file

    blogs = root / "blogs"
    for prefix in ("", "en/"):
        for name in ("index.html", "index.md", "index.xml", "llms.txt", "navigation.json"):
            require(blogs / prefix / name)
        for column in COLUMNS:
            require(blogs / prefix / column / "index.html")
        home = Page((blogs / prefix / "index.html").read_text())
        if home.template != template:
            raise SystemExit(f"{prefix or 'zh'} rendered {home.template}, expected {template}")
        if home.template_options != {"journal", "topics", "reading"} - {template}:
            raise SystemExit(f"{prefix or 'zh'} is missing alternative blog templates")
        expected_title = (
            "Engineering Blog & Releases | XWork Technologies"
            if prefix == "en/"
            else "工程博客与技术发布 | XWork Technologies"
        )
        if home.title != expected_title:
            raise SystemExit(f"{prefix or 'zh'} rendered title {home.title!r}, expected {expected_title!r}")
        if not home.description:
            raise SystemExit(f"{prefix or 'zh'} homepage is missing meta description")
        expected_canonical = f"https://{CANONICAL_HOST}/blogs/{prefix}"
        if home.canonical != expected_canonical:
            raise SystemExit(f"{prefix or 'zh'} homepage canonical {home.canonical!r}, expected {expected_canonical!r}")
        if home.og.get("og:type") != "website" or home.og.get("og:url") != expected_canonical or not home.og.get("og:title") or not home.og.get("og:description"):
            raise SystemExit(f"{prefix or 'zh'} homepage OpenGraph tags incomplete: {home.og}")
        nodes = graph_nodes(home.jsonld)
        node_types = {node.get("@type"): node for node in nodes}
        if "CollectionPage" not in node_types or "BreadcrumbList" not in node_types:
            raise SystemExit(f"{prefix or 'zh'} homepage JSON-LD missing CollectionPage or BreadcrumbList: {home.jsonld}")
        if node_types["CollectionPage"].get("publisher") != {"@id": ORGANIZATION_ID}:
            raise SystemExit(f"{prefix or 'zh'} homepage CollectionPage publisher mismatch: {node_types['CollectionPage']}")

    for asset in ("css/*.css", "js/*.js", "offline-search-index.*.json", "webfonts/*.woff2"):
        if not list(blogs.glob(asset)):
            raise SystemExit(f"No generated asset matches {asset}")

    if sum(report["articles"].values()) != len(set(report["pages"].values())):
        raise SystemExit("Two knowledge files have the same public URL")
    translations = 0
    for route in report["pages"].values():
        file = require(path_for(route) / "index.html")
        require(path_for(route) / "index.md")
        page = Page(file.read_text())
        if not page.canonical or unquote(page.canonical) != unquote(f"https://{CANONICAL_HOST}{route}"):
            raise SystemExit(f"Unexpected canonical for {route}: {page.canonical}")
        if not page.title.endswith("| XWork Technologies"):
            raise SystemExit(f"Unexpected title for {route}: {page.title!r}")
        if not page.description:
            raise SystemExit(f"Missing meta description for {route}")
        nodes = graph_nodes(page.jsonld)
        node_types = {node.get("@type"): node for node in nodes}
        if "BlogPosting" not in node_types or "BreadcrumbList" not in node_types:
            raise SystemExit(f"Article JSON-LD missing BlogPosting or BreadcrumbList for {route}: {page.jsonld}")
        posting = node_types["BlogPosting"]
        if posting.get("publisher") != {"@id": ORGANIZATION_ID}:
            raise SystemExit(f"Article publisher mismatch for {route}: {posting.get('publisher')}")
        author = posting.get("author")
        if isinstance(author, list):
            if not author or any(item.get("@type") != "Person" or not item.get("name") for item in author):
                raise SystemExit(f"Invalid author list for {route}: {author}")
        elif not isinstance(author, dict) or (
            author.get("@type") == "Person" and not author.get("name")
        ) or (
            author.get("@type") == "Organization" and author.get("name") != "XWork Technologies LLC"
        ) or author.get("@type") not in {"Person", "Organization"}:
            raise SystemExit(f"Invalid author schema for {route}: {author}")
        if any(item != page.canonical for item in page.translations):
            translations += 1
    if translations != report["pairs"] * 2:
        raise SystemExit(f"Expected {report['pairs'] * 2} translated pages, found {translations}")

    missing = set()
    for file in blogs.rglob("*.html"):
        relative = "/" + file.relative_to(root).as_posix()
        if relative.endswith("/index.html"):
            relative = relative.removesuffix("index.html")
        page = Page(file.read_text())
        for link, is_asset in [(x, False) for x in page.links] + [(x, True) for x in page.assets]:
            parsed = urlsplit(link)
            if parsed.scheme not in {"", "https", "http"} or (parsed.netloc and parsed.netloc != CANONICAL_HOST):
                continue
            path = urlsplit(urljoin(relative, parsed.path)).path
            if not path.startswith("/blogs/"):
                if is_asset:
                    missing.add((relative, link))
                continue
            target = path_for(path)
            if not target.is_file() and not (target / "index.html").is_file() and path not in report["legacy"]:
                missing.add((relative, link))
    if missing:
        sample = "\n".join(f"{page} -> {link}" for page, link in sorted(missing)[:30])
        raise SystemExit(f"{len(missing)} unresolved mounted URLs:\n{sample}")

    for file in blogs.rglob("*.css"):
        for value in re.findall(r"url\(\s*['\"]?([^'\")]+)", file.read_text()):
            if value.startswith(("/css/", "/js/", "/webfonts/", "/fonts/")):
                raise SystemExit(f"Root asset in {file}: {value}")
    print(f"Verified {len(report['pages'])} articles, {report['pairs']} translation pairs, {template} template")


def verify_docs(root):
    manifest = json.loads((root / "manifest.json").read_text())
    for document in (root / "docs").rglob("*.html"):
        try:
            document.read_text(encoding="utf-8")
        except UnicodeDecodeError as error:
            raise SystemExit(f"Invalid UTF-8 in {document}: {error}") from error
    routes = re.findall(r"\]\((https?://[^)]+)\)", (root / "docs/llms.txt").read_text())
    sitemap = ElementTree.parse(root / "docs/sitemap.xml")
    locations = {unquote(element.text) for element in sitemap.findall(".//{*}loc")}
    if len(routes) != manifest["docCount"] or len(locations) != len(routes) + 1:
        raise SystemExit("The docs Markdown index or sitemap is incomplete")
    for route in routes:
        parsed = urlsplit(route)
        if not parsed.path.startswith("/docs/") or not parsed.path.endswith("/index.md"):
            raise SystemExit(f"Invalid docs Markdown URL: {route}")
        target = root / unquote(parsed.path.lstrip("/"))
        if not target.is_file() or unquote(route.removesuffix("/index.md")) not in locations:
            raise SystemExit(f"Missing docs Markdown representation: {route}")
    print(f"Verified {len(routes)} canonical Markdown documents and the docs sitemap")


def extend_redirects(root, report):
    file = root / "_redirects"
    existing = file.read_text().replace("/blog /blogs 301\n", "/blog /blogs/ 301\n")
    aliases = report["legacy"]
    if set(aliases) & set(report["pages"].values()):
        raise SystemExit("A legacy redirect shadows a canonical article")
    lines = []
    for source, target in sorted(aliases.items()):
        for form in (source.rstrip("/"), source):
            line = f"{form} {target} 301"
            if len(line) > 1000:
                raise SystemExit(f"Pages redirect exceeds its size limit: {source}")
            lines.append(line)
    if len(lines) + len(existing.splitlines()) > 2000:
        raise SystemExit("Blog aliases exceed the Pages redirect limit")
    file.write_text("\n".join(lines) + "\n" + existing)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("bundle", type=Path)
    parser.add_argument("report", type=Path)
    parser.add_argument("template", choices=("journal", "topics", "reading"))
    parser.add_argument("--write-redirects", action="store_true")
    args = parser.parse_args()
    data = json.loads(args.report.read_text())
    verify(args.bundle, data, args.template)
    if args.write_redirects:
        verify_docs(args.bundle)
        extend_redirects(args.bundle, data)

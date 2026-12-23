"""Makes fixture.zim, the small bilingual file the tests use.

Run it only to change the fixture:  python3 testdata/make_fixture.py
It needs the official library, to prove our reader against files we did not
write ourselves:  pip install libzim

The texts were written for this project. The facts are simplified and only
meant for tests.
"""
import pathlib
from libzim.writer import Creator, Hint, Item, StringProvider

FILLER = "".join(f"<p>The old town has {n} narrow lanes with shops, cafés and small museums worth a slow walk.</p>" for n in range(3, 90))

ARTICLES = {
    "Reykjavik": f"""<p><b>Reykjavik</b> is the capital of Iceland<sup class="reference"><a>[1]</a></sup> and its largest port.</p>
      <h2>Understand</h2>{FILLER}
      <h2>Buy</h2><h3>Tipping</h3><p>Tipping is not expected in Iceland. Service is included in the price.</p>
      <h2>Stay safe</h2><p>In an emergency call 112. Tap water is safe to drink.</p>
      <h2>References</h2><ol class="references"><li>A made-up reference about tipping tipping tipping.</li></ol>""",
    "Avogadro constant": """<p>The Avogadro constant is 6.02214076×10<sup>23</sup> per mole.<sup class="reference">[2]</sup>
      Water is H<sub>2</sub>O. The 19<sup>th</sup> century named it. Energy is
      <span class="mwe-math-element"><math alttext="{\\displaystyle E=mc^{2}}"><mi>E</mi></math><img class="mwe-math-fallback-image-inline" alt="{\\displaystyle E=mc^{2}}"></span>.</p>""",
    "Cruise ports": """<p>Ports and how far they lie from town.</p>
      <table class="infobox"><tr><th>Season</th><td>May to October</td></tr></table>
      <table class="wikitable"><tr><th>Port</th><th>Walk to town (min)</th></tr>
        <tr><td>Juneau</td><td>5</td></tr><tr><td>Skagway</td><td>9</td></tr><tr><td>Civitavecchia</td><td>20</td></tr></table>
      <table class="navbox"><tr><td>Navigation junk Juneau Juneau</td></tr></table>""",
    "Java": "<p>Java is an island of Indonesia. Jakarta lies on it.</p>",
    "Java (programming language)": "<p>Java is a programming language made at Sun Microsystems in 1995.</p>",
    "Python (programming language)": "<p>Python is a programming language by Guido van Rossum. It influenced Rust.</p>",
    "臺北": """<p>臺北是臺灣的首都，捷運很方便。</p><h2>用餐</h2><p>夜市通常只收現金。餐廳不需要給小費，但可能加收一成服務費。</p>
      <h2>外部連結</h2><p>這裡只有連結。</p>""",
    "东京": """<p>东京是日本的首都。</p><h2>购物</h2><h3>小费</h3><p>日本没有给小费的习惯，给小费可能让店员为难。</p>
      <h2>紧急情况</h2><p>报警请拨110，急救和火警请拨119。</p>""",
    "量子力学": "<p>量子力学是描述微观物质的物理学理论。普朗克在1900年提出能量量子化。</p>",
}
REDIRECTS = {"Rejkjavik": "Reykjavik", "Capital of Iceland": "Reykjavik", "台北市": "臺北", "Tokyo": "东京"}


class Page(Item):
    def __init__(self, title, body):
        super().__init__()
        self.title, self.body = title, body

    def get_path(self):
        return self.title.replace(" ", "_")

    def get_title(self):
        return self.title

    def get_mimetype(self):
        return "text/html"

    def get_hints(self):
        return {Hint.FRONT_ARTICLE: True}

    def get_contentprovider(self):
        return StringProvider(f"""<!DOCTYPE html><html><head><title>{self.title}</title><style>p{{}}</style></head><body>
          <h1 class="section-heading"><span>{self.title}</span></h1><script>var junk = "tipping";</script>{self.body}</body></html>""")


out = pathlib.Path(__file__).with_name("fixture.zim")
out.unlink(missing_ok=True)
with Creator(str(out)).config_indexing(True, "eng") as c:
    c.set_mainpath("Reykjavik")
    for t, b in ARTICLES.items():
        c.add_item(Page(t, b))
    for a, t in REDIRECTS.items():
        c.add_redirection(a.replace(" ", "_"), a, t.replace(" ", "_"), {Hint.FRONT_ARTICLE: True})
    for k, v in {"Title": "Test guide", "Language": "eng,zho", "Date": "2026-12-01", "Creator": "wiki-aboard", "License": "MIT"}.items():
        c.add_metadata(k, v)

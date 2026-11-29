import pymupdf
for src in [r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\tj_liutong_zhidu.pdf", r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\tj_liutong_xize.pdf"]:
    d=pymupdf.open(src)
    tot="".join((p.get_text() for p in d))
    print("=====", src.split("\\")[-1], "pages:", d.page_count, "textlen:", len(tot))
    print(tot[:1200])
    print("..............")

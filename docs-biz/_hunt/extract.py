import pypdf, sys
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.pdf"
out=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.txt"
r=pypdf.PdfReader(src)
txt=[(p.extract_text() or "") for p in r.pages]
full="\n".join(txt)
open(out,"w",encoding="utf-8").write(full)
print("pages:",len(r.pages),"chars:",len(full))
print("----- first 2000 -----")
print(full[:2000])

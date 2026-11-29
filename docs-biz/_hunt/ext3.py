import pymupdf, re
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\tj_liutong_zhidu.pdf"
out=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\tj_liutong_zhidu.txt"
d=pymupdf.open(src)
tot="\n".join((p.get_text() for p in d))
open(out,"w",encoding="utf-8").write(tot)
print("len",len(tot))
# print 目录 & 报表目录 area
i=tot.find("报表目")
print("=== around 目录 ===")
print(tot[i:i+1500] if i>=0 else "no 报表目")

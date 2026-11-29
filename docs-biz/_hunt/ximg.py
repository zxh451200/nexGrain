import pymupdf
src=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt\gf_tongchuan_guifan.pdf"
d=r"D:\home\work\data\xxx\nexGrain\docs-biz\_hunt"
doc=pymupdf.open(src)
pg=doc[0]
imgs=pg.get_images(full=True)
print("img0 meta:",imgs[0])
x0=imgs[0][0]
info=doc.extract_image(x0)
print({k:v for k,v in info.items() if k!="image"})
open(rf"{d}\raw_p1.{info['ext']}","wb").write(info["image"])
# also try pixmap with alpha
for i in [0,1,2]:
    p=doc[i]
    pix=p.get_pixmap(dpi=150, alpha=False, colorspace=pymupdf.csRGB)
    pix.save(rf"{d}\pixRGB_{i+1}.png")
    print("saved",i+1,pix.width,pix.height,"samples",pix.samples[:3])

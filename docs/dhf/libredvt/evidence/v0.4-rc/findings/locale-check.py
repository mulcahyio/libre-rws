import locale,os,ctypes,glob
print("env:",{k:v for k,v in os.environ.items() if k.startswith(("LC_","LANG","LOCPATH","GCONV"))})
c=ctypes.CDLL(None); c.setlocale.restype=ctypes.c_char_p; c.__ctype_get_mb_cur_max.restype=ctypes.c_size_t
for n in ("","C","C.UTF-8","he_IL","he_IL.CP1255","yi_US","yi_US.CP1255","vi_VN.CP1258","he_IL.UTF-8"):
    r=c.setlocale(0,n.encode()); print(repr(n),"->",r,"MB_CUR_MAX",c.__ctype_get_mb_cur_max())
print("locale files:",glob.glob("/usr/lib/locale/*"),"charmaps:",os.path.isdir("/usr/share/i18n/charmaps"),"gconv:",glob.glob("/usr/lib/x86_64-linux-gnu/gconv/*1255*"))

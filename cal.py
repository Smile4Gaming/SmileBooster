import json,re,sys,os,subprocess,urllib.request,difflib,unicodedata,time
G="https://huggingface.co/linkstar612/polyvox-whisper-ggml/resolve/main/ggml-oddadmix-ar-turbo-q8_0.bin"
N="https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin"
def sh(*a): subprocess.run(a,check=True)
def get(u,f):
    if not os.path.exists(f): sh("curl","-sSfL","--retry","4","-o",f,u)
def rows(conf,n):
    b=f"https://huggingface.co/datasets/google/fleurs/resolve/main/data/{conf}/"
    get(b+"test.tsv",conf+".tsv"); get(b+"audio/test.tar.gz",conf+".tgz"); sh("tar","-xzf",conf+".tgz","--one-top-level="+conf)
    P={f:os.path.join(d,f) for d,_,fs in os.walk(conf) for f in fs}; out=[];seen=set()
    for l in open(conf+".tsv",encoding="utf-8"):
        c=l.rstrip("\n").split("\t")
        if c[0] in seen or c[1] not in P: continue
        seen.add(c[0]); out.append((P[c[1]],c[2]))
        if len(out)==n: break
    return out
def norm(s):
    s="".join(c for c in s.lower() if not unicodedata.combining(c) and c!="ـ")
    for a,b in (("أ","ا"),("إ","ا"),("آ","ا"),("ى","ي"),("ة","ه")): s=s.replace(a,b)
    return "".join(c for c in s if c.isalnum())
get(G if sys.argv[1][0]=="g" else N,sys.argv[1][0]+".bin")
def build(conf,n):
    refs=[];t=0;ls=[]
    for i,r in enumerate(rows(conf,n)):
        f=f"{conf}{i}"
        sh("ffmpeg","-v","error","-y","-i",r[0],"-af","loudnorm=I=-20,apad=pad_dur=1","-ar","16000","-ac","1",f+".wav")
        d=float(subprocess.check_output(["ffprobe","-v","error","-show_entries","format=duration","-of","csv=p=0",f+".wav"]))
        refs.append((t,t+d,r[1])); t+=d; ls.append(f"file '{f}.wav'\n")
    open("l.txt","w").writelines(ls); sh("ffmpeg","-v","error","-y","-f","concat","-i","l.txt",conf+".wav"); return refs
def run(model,wav,lang,refs,tag):
    sh("./w/build/bin/whisper-cli","-m",model,"-f",wav,"-l",lang,"-ojf","-of","out","-ml","42","-sow","-sns","-t","4","-np")
    j=json.loads(open("out.json","rb").read().decode("latin-1"))
    W=[]
    for k,s in enumerate(j["transcription"]):
        cur=None
        for t in s["tokens"]:
            x=t["text"]
            if x.startswith("[_") or x.startswith("<|") or not x: continue
            if cur is None or x.startswith(" "): cur=[t["offsets"]["from"]/1000,"",[],k]; W.append(cur)
            cur[1]+=x; cur[2].append(t["p"])
    for w in W: w[1]=w[1].encode("latin-1").decode("utf-8","replace").strip()
    print("DATA "+json.dumps({"tag":tag,"refs":refs,"w":[[round(w[0],2),w[1],[round(p,3) for p in w[2]],w[3]] for w in W]},ensure_ascii=True))
K=sys.argv[1]; M=K[0]+".bin"; PT=len(K)>1
ar=build("ar_eg",18); en=build("en_us",10)
for snr,g in (("noisy",.18),("very",.45)):
    sh("ffmpeg","-v","error","-y","-i","ar_eg.wav","-f","lavfi","-i",f"anoisesrc=c=pink:a={g}:r=16000:s=5","-filter_complex","[0][1]amix=2:duration=first:normalize=0","-ac","1",snr+".wav")
T=0.94 if K.endswith("p") else 1
for w,l,r in (("ar_eg","ar",ar),("noisy","ar",ar),("very","ar",ar),("en_us","en",en)):
    if l=="en" and K[0]=="g": continue
    f=w+".wav"
    if PT: sh("ffmpeg","-v","error","-y","-i",f,"-af",f"atempo={T},highpass=f=90","-ar","16000","-ac","1","p.wav"); f="p.wav"
    run(M,f,l,r,K+" "+w)

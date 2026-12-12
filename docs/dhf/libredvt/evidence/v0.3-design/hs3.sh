apt-get update -qq >/dev/null && apt-get install -y -qq openssl >/dev/null 2>&1
(sleep 8; ) | openssl s_server -accept 4435 -cert c.pem -key k.pem -naccept 1 -trace > srv.log 2>&1 &
sleep 3
python3 cli.py default 4435 2>&1 | grep -v Deprec
sleep 1
grep -iE "NamedGroup|key_share|group" srv.log | sort | uniq -c | head -8

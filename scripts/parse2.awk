BEGIN{FS="\t"}
function join(a,b,n,   i,s){ s=""; for(i=b;i<=n;i++){ v=a[i]; gsub(/[ \r]/,"",v); s=s (i>b?",":"") v } return s }
/^\[/ {sec=$0; gsub(/^\[|\]$/,"",sec); next}
/^algo_type/ {gsub(/[ \r]/,"",$2); type=$2; next}
/^device/ {gsub(/[ \r]/,"",$2); dev=$2; next}
/^trig/ {T=join($0,2,NF); next}
/^target/ {G=join($0,2,NF);
  if (dev ~ /^(battery|gpu|cdsp|thermal_max_brightness|wifi_limit|modem_level|modem_limit|torch_level|ddr_min_freq|market_download_limit|voice_limit|cpu0|cpu6|cpu-cluster0|cpu-cluster1|thermal_fcc_override|temp_state|wireless_charge|wireless|battery)$/ && (type=="ss"||type=="monitor"||type=="sic"))
    printf "%-15s|%-8s|%-30s|%s|%s\n", dev, type, sec, T, G;
  next}

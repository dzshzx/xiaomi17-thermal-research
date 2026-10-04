BEGIN{FS="\t"}
/^\[/ {sec=$0; gsub(/^\[|\]$/,"",sec); next}
/^algo_type/ {v=$2; gsub(/[ \r]/,"",v); type=v; next}
/^device/ {v=$2; gsub(/[ \r]/,"",v); dev=v; next}
/^trig/ {T=""; for(i=2;i<=NF;i++){v=$i; gsub(/[ \r]/,"",v); T=T (i>2?",":"") v}; next}
/^target/ {G=""; for(i=2;i<=NF;i++){v=$i; gsub(/[ \r]/,"",v); G=G (i>2?",":"") v};
  if (dev ~ /^(battery|gpu|cdsp|thermal_max_brightness|wifi_limit|modem_level|modem_limit|torch_level|ddr_min_freq|market_download_limit|voice_limit|cpu0|cpu6|thermal_fcc_override|temp_state|wireless_charge)$/ && (type=="ss"||type=="monitor"||type=="sic"))
    printf "%-15s|%-8s|%-28s|%s|%s\n", dev, type, sec, T, G;
  next}

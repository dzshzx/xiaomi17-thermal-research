BEGIN{FS="\t"}
/^\[/ {sec=$0; gsub(/^\[|\]$/,"",sec); next}
/^algo_type/ {gsub(/[ \r]/,"",$2); type=$2; next}
/^device/ {gsub(/[ \r]/,"",$2); dev=$2; next}
/^sensor/ {gsub(/[ \r]/,"",$2); sen=$2; next}
/^trig/ {shift_t=$2; next}
/^target/ {tgt=$2; gsub(/[ \r]/,"",tgt);
  if (dev ~ /^(battery|gpu|cdsp|thermal_max_brightness|wifi_limit|modem_level|modem_limit|torch_level|ddr_min_freq|market_download_limit|voice_limit|cpu0|cpu6|cpu-cluster0|cpu-cluster1|thermal_fcc_override|temp_state|wireless_charge|hotplug_cpu7\+hotplug_cpu4\+hotplug_cpu5|boost_limit)$/ && (type=="ss"||type=="monitor"||type=="sic"))
    printf "%-16s %-13s %-46s %s\n", dev, type, shift_t, tgt;
  next}

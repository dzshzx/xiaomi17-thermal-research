BEGIN{FS="\t"}
/^\[/ {sec=$0; gsub(/^\[|\]$/,"",sec); next}
/^trig/ {T=""; for(i=2;i<=NF;i++){v=$i; gsub(/[ \r]/,"",v); T=T (i>2?",":"") v}; next}
/^target/ {G=""; for(i=2;i<=NF;i++){v=$i; gsub(/[ \r]/,"",v); G=G (i>2?",":"") v};
 if (sec ~ /(SS-CPU0|SS-CPU6|MONITOR-BAT|SIC-BAT|MONITOR-GPU)$/) printf "%-18s | %-46s | %s\n", sec, T, G; next}

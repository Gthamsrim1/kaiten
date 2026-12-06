# micro

_2026-12-06T16:12Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1665	    744577 ns/op	  88.02 MB/s	   89003 B/op	     116 allocs/op
BenchmarkSplit1MB-16               	     100	  11679484 ns/op	  89.78 MB/s	 1381315 B/op	    1606 allocs/op
BenchmarkSplit10MB-16              	      10	 110490778 ns/op	  94.90 MB/s	16672864 B/op	   16052 allocs/op
BenchmarkSplit100MB-16             	       1	1119179677 ns/op	  93.69 MB/s	172756032 B/op	  160324 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  11890850 ns/op	  88.18 MB/s	 1381942 B/op	    1631 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  12076773 ns/op	  86.83 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	      97	  12147548 ns/op	  86.32 MB/s	 2050240 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     103	  11072152 ns/op	  94.70 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     100	  11102887 ns/op	  94.44 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      12	  90571873 ns/op	 185.24 MB/s	 1747933 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	225902698	         5.440 ns/op	 183.81 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	16.953s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	    8286	    131119 ns/op	 499.82 MB/s	     689 B/op	       5 allocs/op
BenchmarkPutRandom-16          	     812	   1378273 ns/op	  47.55 MB/s	  149996 B/op	      34 allocs/op
BenchmarkPutDuplicate-16       	   13497	     88029 ns/op	 744.49 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  249249	      5226 ns/op	12540.70 MB/s	      18 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   13611	     86956 ns/op	 753.67 MB/s	     785 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	13.232s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       7	 144713938 ns/op	 143.30 MB/s	25544506 B/op	   24456 allocs/op
BenchmarkMerge5x5000-16      	     132	   8909082 ns/op	 3133339 B/op	   54209 allocs/op
BenchmarkSaveLoad20000-16    	      75	  14830994 ns/op	 6557395 B/op	   21215 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	6.534s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	 6442980	       188.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 3337710	       326.5 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 1857800	       646.4 ns/op	     331 B/op	       0 allocs/op
BenchmarkMemorySize-16             	24260797	        52.85 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 3791502	       316.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 3743330	       342.9 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	11.252s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  496430	      3035 ns/op	     696 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  498034	      2643 ns/op	     655 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 2109493	       576.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 4399444	       258.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 4263637	       268.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 4209794	       289.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1087088	      1187 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   15535	     86737 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1605	    648576 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  531234	      2845 ns/op	     686 B/op	       5 allocs/op
BenchmarkRename-16                	 1000000	      1146 ns/op	      48 B/op	       3 allocs/op
BenchmarkRenameMove-16            	 2225706	       515.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4007337	       294.3 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3251149	       371.4 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	25646917	        41.78 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 3364417	       370.7 ns/op	     138 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	38.977s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.3923 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.443s
```

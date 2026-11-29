# micro

_2026-11-29T18:47Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1652	    757152 ns/op	  86.56 MB/s	   89091 B/op	     106 allocs/op
BenchmarkSplit1MB-16               	     128	   9467921 ns/op	 110.75 MB/s	 1383920 B/op	    1624 allocs/op
BenchmarkSplit10MB-16              	      13	  92235556 ns/op	 113.68 MB/s	16669472 B/op	   16032 allocs/op
BenchmarkSplit100MB-16             	       2	 889017307 ns/op	 117.95 MB/s	172743684 B/op	  160260 allocs/op
BenchmarkSplit1MBRandom-16         	     126	   9685037 ns/op	 108.27 MB/s	 1381186 B/op	    1621 allocs/op
BenchmarkSplit1MBRepeated-16       	     133	   8835570 ns/op	 118.68 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     122	   9706770 ns/op	 108.03 MB/s	 2050240 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     129	   9245357 ns/op	 113.42 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     134	   9004618 ns/op	 116.45 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      15	  70931103 ns/op	 236.53 MB/s	 1398369 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	262529247	         4.392 ns/op	 227.67 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	22.366s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   15579	     75763 ns/op	 865.01 MB/s	     660 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    5245	    212818 ns/op	 307.94 MB/s	  150012 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   16110	     72204 ns/op	 907.65 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  268356	      3775 ns/op	17358.52 MB/s	      17 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   16165	     76468 ns/op	 857.04 MB/s	     879 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	10.278s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	      10	 108469390 ns/op	 191.18 MB/s	21030632 B/op	   28500 allocs/op
BenchmarkMerge5x5000-16      	     150	   7963057 ns/op	 3128567 B/op	   54142 allocs/op
BenchmarkSaveLoad20000-16    	     123	   9983954 ns/op	 6372940 B/op	   20821 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.886s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	11875384	        96.26 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7209854	       158.4 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 4399672	       305.4 ns/op	     341 B/op	       0 allocs/op
BenchmarkMemorySize-16             	42553155	        28.52 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 5760106	       208.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 6961000	       161.3 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.154s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  959611	      1649 ns/op	     694 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  878060	      1463 ns/op	     593 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3195570	       400.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7913338	       159.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 8155870	       136.9 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8534227	       137.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1892074	       628.6 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25161	     46417 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    2067	    558384 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  606022	      2127 ns/op	     666 B/op	       5 allocs/op
BenchmarkRename-16                	 1352202	       812.0 ns/op	      48 B/op	       3 allocs/op
BenchmarkRenameMove-16            	 2662567	       429.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4990612	       242.8 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3801618	       309.5 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	33945720	        33.07 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4180198	       313.5 ns/op	     139 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	35.667s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.5552 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.619s
```

# micro

_2026-11-29T11:03Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1513	    833372 ns/op	  78.64 MB/s	   89792 B/op	     114 allocs/op
BenchmarkSplit1MB-16               	     110	  11888619 ns/op	  88.20 MB/s	 1385200 B/op	    1612 allocs/op
BenchmarkSplit10MB-16              	      12	 100564663 ns/op	 104.27 MB/s	16673216 B/op	   16050 allocs/op
BenchmarkSplit100MB-16             	       1	1018211810 ns/op	 102.98 MB/s	172763976 B/op	  160554 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  13575569 ns/op	  77.24 MB/s	 1385154 B/op	    1588 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  10009098 ns/op	 104.76 MB/s	 1222852 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     100	  10776234 ns/op	  97.30 MB/s	 2050244 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     100	  10794630 ns/op	  97.14 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	      63	  16379476 ns/op	  64.02 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      14	 102593223 ns/op	 163.53 MB/s	 1498244 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	266666448	         4.641 ns/op	 215.45 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	17.080s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	    8944	    116420 ns/op	 562.93 MB/s	     798 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    5845	    197236 ns/op	 332.27 MB/s	  150590 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   15518	     74956 ns/op	 874.32 MB/s	     720 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  267091	      3862 ns/op	16970.86 MB/s	      16 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   14685	    102113 ns/op	 641.80 MB/s	     944 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	11.604s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	      10	 111637301 ns/op	 185.75 MB/s	21805590 B/op	   28502 allocs/op
BenchmarkMerge5x5000-16      	     146	   8278841 ns/op	 3129227 B/op	   54156 allocs/op
BenchmarkSaveLoad20000-16    	     110	   9871592 ns/op	 6375885 B/op	   20874 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.752s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	12097605	        99.57 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7228761	       165.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 4107114	       450.5 ns/op	     365 B/op	       0 allocs/op
BenchmarkMemorySize-16             	40512730	        28.63 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4448640	       246.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 7460773	       159.2 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.753s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  917508	      1699 ns/op	     664 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	 1000000	      1546 ns/op	     655 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3646126	       415.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7563228	       144.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 8593780	       148.4 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8325348	       142.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1922511	       640.8 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25228	     47382 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1881	    746395 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  608763	      2151 ns/op	     666 B/op	       5 allocs/op
BenchmarkRename-16                	 1601485	      1003 ns/op	     152 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2781934	       416.1 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4845573	       245.7 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3384909	       355.0 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	32841964	        38.49 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 2979998	       474.7 ns/op	     131 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	45.230s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.3158 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.400s
```

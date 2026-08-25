# mdview Performance Report

This report exercises styled Markdown and **inline local images** in one realistic document.

## Highlights

- Median latency fell by 34%.
- Throughput stayed stable as concurrency increased.
- Both charts are loaded relative to this report file.

## Latency results

The first chart appears after this introduction and before its interpretation.

![Latency by release](./images/latency.png)

The latest release has the narrowest latency distribution, with the largest improvement at the 95th percentile.

| Release | p50 | p95 | Requests |
|:--|--:|--:|--:|
| v0.1 | 118 ms | 310 ms | 25,000 |
| v0.2 | 92 ms | 221 ms | 25,000 |
| v0.3 | 78 ms | 184 ms | 25,000 |

## Reproduction

```go
for _, concurrency := range []int{1, 4, 8, 16} {
	benchmark(concurrency, 30*time.Second)
}
```

## Throughput results

Text immediately before the second image confirms its intended position.

![Throughput by concurrency](./images/throughput.png)

Text immediately after the second image confirms rendering resumes beneath it. Throughput scales nearly linearly through eight workers and then levels off.

### Conclusion

The change is ready for a longer soak test before production rollout.

## Extended Markdown

The familiar identity $a^2 + b^2 = c^2$ remains readable inline.[^fixture]

$$
\frac{-b \pm \sqrt{b^2 - 4ac}}{2a}
$$

> [!NOTE]
> This report contains synthetic fixture data for testing `mdview`; it is not a real benchmark result.

[^fixture]: The numbers and charts are deterministic examples created specifically for this test document.

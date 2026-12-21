const nextConfig = {
  trailingSlash: false,
  async redirects() {
    return [
      { source: "/old-docs", destination: "/docs/intro", permanent: true },
    ];
  },
  async rewrites() {
    return [
      { source: "/healthz", destination: "/api/health" },
    ];
  },
  async headers() {
    return [
      {
        source: "/(.*)",
        headers: [
          { key: "X-Powered-By", value: "Native-Next-2027" },
        ],
      },
    ];
  },
};

export default nextConfig;

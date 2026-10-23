class LyricsDisplay < Formula
  desc "Show real-time Apple Music lyrics in the macOS menu bar"
  homepage "https://github.com/AKAama/lyrics-display"
  url "https://github.com/AKAama/lyrics-display/archive/refs/tags/v0.2.2.tar.gz"
  sha256 "6393eb313c6e51fb32b6fa73411b3bc97deb908a03e0607f187ce551645723c2"
  license "MIT"

  depends_on "go" => :build
  depends_on macos: :ventura

  def install
    ldflags = %W[
      -s
      -w
      -X main.version=#{version}
    ]

    system "go", "build", *std_go_args(ldflags: ldflags), "."
  end

  service do
    run [opt_bin/"lyrics-display", "--service"]
    keep_alive true
    log_path var/"log/lyrics-display.log"
    error_log_path var/"log/lyrics-display.log"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/lyrics-display --version")
  end
end

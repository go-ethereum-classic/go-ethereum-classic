(function() {
  var repo = "https://github.com/go-ethereum-classic/go-ethereum-classic/releases/tag/";
  setInterval(function() {
    var m = location.pathname.match(/\/(\d+\.\d+\.\d+)\//);
    if (m) {
      var tagURL = repo + "v" + m[1] + "-etc.1";
      document.querySelectorAll("a.md-source").forEach(function(link) {
        if (link.href !== tagURL) link.href = tagURL;
      });
    }
    // Open external links (other hosts, e.g. GitHub) in a new tab.
    document.querySelectorAll("a[href]").forEach(function(a) {
      if (a.hostname && a.hostname !== location.hostname && !a.target) {
        a.target = "_blank";
        a.rel = "noopener";
      }
    });
  }, 500);
})();

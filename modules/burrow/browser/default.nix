{ yoq, burrow, ... }:
{
  burrow.browser = {
    includes = [
      yoq.browser
      burrow.graphics
    ];

    homeManager =
      { ... }:
      {
        programs.librewolf = {
          profiles.default = {
            containersForce = true;
            containers.AI = {
              id = 1;
              icon = "fingerprint";
              color = "yellow";
            };
          };

          # Sites kept out of "clear history"/cookie purges.
          policies.Cookies.Allow = [
            "https://perplexity.ai"
            "https://github.com"
          ];
        };
      };
  };
}

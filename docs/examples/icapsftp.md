# icapsftp example plugin

This example plugin integrates the `vdasftp` SFTP client plugin that provides access to files available on a SFTP server.

![icapsftp plugin deployment](images/vdasync-icapsftp.png "icapsftp plugin deployment schema")

When used in push mode to write data on the SFTP server,
it integrates with an anti-virus scanning service
using the ICAP protocol in
[respmod](https://www.rfc-editor.org/info/rfc3507/#section-3.2).
Only files scanned successfuly are written to the SFTP server.

Access to the source DSS is optimal as the plugin keeps read file on local cache until it is scanned.
The cached data is encrypted so that unscanned data viruses cannot propagate on the host
executing `vdasync` and its plugin.
It is thus safe to deactivate antivirus scanning on this host.
Pipeline behavior is optimal as any data read from the source is pushed on the fly to the ICAP server.

## Usage

Plugin is `icapsftp` and its arguments can be found with `icapsftp -help`. Main arguments are:

    -sftpaddress string
            SFTP server address (default "localhost:22")
    -sftpident string
            SSH identity file to authenticate
    -sftpkhfile string
        known_hosts file, defaults to $HOME/.ssh/known_hosts
    -sftpnohkc
            ignore host key, insecure, equivalent of ssh StrictHostKeychecking=no
    -sftproot string
            root path from SFTP server root where files are served
    -sftpuser string
            SFTP server login
    -conc int
            number of concurrent activities

The concurrency argument enables using as many SFTP clients plus one,
that may be used in parallel when uploading or downloading data files
during configuration.

### Configuration sample

The following configuration

    pluginsOptions:
      clientCertPath: /path/to/client_cert
      clientKeyPath: /path/to/client_key
      certPath: /path/to/plugin_cert
      keyPath: /path/to/plugin_key
      caCertPath: /path/to/ca_cert
    plugins:
    - name: sftp_sample
      type: vdasftp
      addArgs:
    - "-sftpuser"
    - sftp-user
    - "-sftpaddress"
    - otvl-sftp-server:22
    - "-sftpident"
    - /home/guest/.ssh/id_ssh_test
    - "-sftproot"
    - /path/to/sftp_root

would be leveraged by vdasync/vdaservice with DSS URL:

    sftp_sample+dss:/path/to/data_file

## Restrictions

Compared to native OS access to files, the SFTP implementation at least on Linux
is not able to set the last modification time of symbolic links.
The synchronization flag `-nomtlink` can be used to ignore
such differences on symbolic links.

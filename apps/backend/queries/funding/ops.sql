-- name: HasWithdrawnTo :one
SELECT EXISTS (
  SELECT 1 FROM money_ops
  WHERE user_id = @user_id::uuid AND kind = 'withdraw' AND status = 'confirmed'
    AND detail ->> 'destination' = @destination::text
);

-- name: HasCabalTransferInFlight :one
SELECT EXISTS (
  SELECT 1 FROM money_ops WHERE cabal_id = @cabal_id::uuid AND status IN ('submitted', 'stuck')
);

-- name: FindAssetByMint :one
SELECT id FROM assets WHERE mint = @mint::text;
